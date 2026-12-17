//go:build linux

// proxvn-shield is the privileged half of the L4 shield: it owns the
// nftables table "inet proxvn_shield" and nothing else. The tunnel server
// asks it for changes over a unix socket (group proxvn, mode 0660) with four
// operations: status, apply, ban, unban. Every value is validated before an
// nft script is built, and the script only ever touches its own table.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"proxvn/backend/internal/shield"
)

type helper struct {
	mu        sync.Mutex
	nft       string
	statePath string
	cfg       shield.Config
	bans      map[string]int64 // prefix -> unix expiry
	applied   bool
	appliedAt int64
	lastErr   string
	allowUID  map[uint32]bool

	statusAt  time.Time
	statusOut *shield.Status
}

type persisted struct {
	Config shield.Config    `json:"config"`
	Bans   map[string]int64 `json:"bans"`
}

const maxBans = 262144

func main() {
	sock := flag.String("socket", shield.DefaultSocket, "unix socket path")
	state := flag.String("state", "/var/lib/proxvn-shield/state.json", "state file")
	nft := flag.String("nft", "", "path to nft (default: search PATH, /usr/sbin/nft)")
	user := flag.String("allow-user", "proxvn", "account allowed to use the socket besides root")
	flag.Parse()
	log.SetFlags(0)

	h := &helper{statePath: *state, bans: map[string]int64{}, allowUID: map[uint32]bool{0: true}}
	h.nft = *nft
	if h.nft == "" {
		if p, err := exec.LookPath("nft"); err == nil {
			h.nft = p
		} else {
			h.nft = "/usr/sbin/nft"
		}
	}
	if uid, ok := lookupUID(*user); ok {
		h.allowUID[uid] = true
	}
	h.load()
	h.mu.Lock()
	if h.cfg.Enabled {
		if err := h.applyLocked(); err != nil {
			log.Printf("shield: initial apply failed: %v", err)
		}
	}
	h.mu.Unlock()

	_ = os.Remove(*sock)
	if err := os.MkdirAll(filepath.Dir(*sock), 0o750); err != nil {
		log.Fatalf("shield: %v", err)
	}
	old := syscall.Umask(0o117) // socket file 0660
	ln, err := net.Listen("unix", *sock)
	syscall.Umask(old)
	if err != nil {
		log.Fatalf("shield: listen: %v", err)
	}
	log.Printf("shield: listening on %s (nft %s, enabled=%v)", *sock, h.nft, h.cfg.Enabled)

	go h.expireLoop()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)
	go func() { <-sig; _ = ln.Close(); os.Exit(0) }()

	sem := make(chan struct{}, 16)
	for {
		c, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			time.Sleep(100 * time.Millisecond)
			continue
		}
		select {
		case sem <- struct{}{}:
			go func() { defer func() { <-sem }(); h.serve(c) }()
		default:
			_ = c.Close()
		}
	}
}

func lookupUID(name string) (uint32, bool) {
	data, err := os.ReadFile("/etc/passwd")
	if err != nil {
		return 0, false
	}
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Split(line, ":")
		if len(f) > 2 && f[0] == name {
			if n, err := strconv.ParseUint(f[2], 10, 32); err == nil {
				return uint32(n), true
			}
		}
	}
	return 0, false
}

func (h *helper) serve(c net.Conn) {
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(30 * time.Second))
	if uc, ok := c.(*net.UnixConn); ok {
		raw, err := uc.SyscallConn()
		if err != nil {
			return
		}
		var cred *syscall.Ucred
		var credErr error
		_ = raw.Control(func(fd uintptr) {
			cred, credErr = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
		})
		if credErr != nil || cred == nil || !h.allowUID[cred.Uid] {
			return
		}
	}
	line, err := shield.ReadLine(bufio.NewReaderSize(c, 64<<10))
	if err != nil {
		return
	}
	var req shield.Request
	resp := shield.Response{OK: true}
	if err := json.Unmarshal(line, &req); err != nil {
		resp = shield.Response{Error: "bad request"}
	} else if err := h.handle(&req, &resp); err != nil {
		resp = shield.Response{Error: err.Error()}
	}
	out, _ := json.Marshal(resp)
	_, _ = c.Write(append(out, '\n'))
}

func (h *helper) handle(req *shield.Request, resp *shield.Response) error {
	switch req.Op {
	case "status":
		st, err := h.status()
		if err != nil {
			return err
		}
		resp.Status = st
		return nil
	case "apply":
		if req.Config == nil {
			return errors.New("missing config")
		}
		cfg := *req.Config
		if err := cfg.Validate(); err != nil {
			return err
		}
		h.mu.Lock()
		defer h.mu.Unlock()
		prev := h.cfg
		h.cfg = cfg
		if err := h.applyLocked(); err != nil {
			h.cfg = prev
			return err
		}
		h.statusAt = time.Time{}
		h.saveLocked()
		log.Printf("shield: applied (enabled=%v mode=%s)", cfg.Enabled, cfg.Mode)
		return nil
	case "ban", "unban":
		if len(req.IPs) == 0 || len(req.IPs) > shield.MaxBanBatch {
			return errors.New("ips: 1 to 4096 addresses")
		}
		if req.Op == "ban" && !shield.ValidBanTTL(req.TTL) {
			return errors.New("ttl: 60 seconds to 30 days")
		}
		return h.banOrUnban(req.Op == "ban", req.IPs, req.TTL)
	}
	return errors.New("unknown op")
}

// ---------------------------------------------------------------- apply

func (h *helper) runNFT(script string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, h.nft, "-f", "-")
	cmd.Stdin = strings.NewReader(script)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(out.String())
		if len(msg) > 400 {
			msg = msg[:400]
		}
		return fmt.Errorf("nft: %v: %s", err, msg)
	}
	return nil
}

func (h *helper) applyLocked() error {
	if !h.cfg.Enabled {
		err := h.runNFT(fmt.Sprintf("table inet %s\ndelete table inet %s\n", shield.Table, shield.Table))
		if err != nil {
			h.lastErr = err.Error()
			return err
		}
		h.applied, h.lastErr = false, ""
		return nil
	}
	script := h.cfg.Render() + h.banScriptLocked(nil)
	if err := h.runNFT(script); err != nil {
		h.lastErr = err.Error()
		return err
	}
	h.applied, h.appliedAt, h.lastErr = true, time.Now().Unix(), ""
	return nil
}

// banScriptLocked renders "add element" lines for the given prefixes, or for
// every live ban when only is nil. Expired bans are skipped.
func (h *helper) banScriptLocked(only []string) string {
	now := time.Now().Unix()
	var b strings.Builder
	keys := only
	if keys == nil {
		for k := range h.bans {
			keys = append(keys, k)
		}
		sort.Strings(keys)
	}
	for _, k := range keys {
		until, ok := h.bans[k]
		if !ok || until <= now {
			continue
		}
		p, err := netip.ParsePrefix(k)
		if err != nil {
			continue
		}
		set := "banned4"
		if !p.Addr().Is4() {
			set = "banned6"
		}
		fmt.Fprintf(&b, "add element inet %s %s { %s timeout %ds }\n", shield.Table, set, k, until-now)
	}
	return b.String()
}

func (h *helper) protected(p netip.Prefix) bool {
	if p.Addr().IsLoopback() || p.Addr().IsUnspecified() || p.Bits() < 8 && p.Addr().Is4() || p.Bits() < 32 && !p.Addr().Is4() {
		return true
	}
	for _, list := range [][]string{h.cfg.Allow, h.cfg.Exempt443} {
		for _, s := range list {
			if q, err := netip.ParsePrefix(s); err == nil && q.Overlaps(p) {
				return true
			}
		}
	}
	return false
}

func (h *helper) banOrUnban(ban bool, ips []string, ttl int) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	var keys []string
	for _, s := range ips {
		p, err := shield.ParsePrefix(s)
		if err != nil {
			return fmt.Errorf("invalid address %q", s)
		}
		k := p.String()
		if ban {
			if h.protected(p) {
				continue
			}
			if _, exists := h.bans[k]; !exists && len(h.bans) >= maxBans {
				h.gcLocked()
				if len(h.bans) >= maxBans {
					return errors.New("ban list full")
				}
			}
			h.bans[k] = time.Now().Unix() + int64(ttl)
		} else {
			delete(h.bans, k)
		}
		keys = append(keys, k)
	}
	defer h.saveLocked()
	h.statusAt = time.Time{}
	if !h.applied || len(keys) == 0 {
		return nil
	}
	if ban {
		// an existing element keeps its old timeout: delete first, ignore errors
		var del strings.Builder
		for _, k := range keys {
			fmt.Fprintf(&del, "delete element inet %s %s { %s }\n", shield.Table, setFor(k), k)
		}
		for _, l := range strings.SplitAfter(del.String(), "\n") {
			if l != "" {
				_ = h.runNFT(l)
			}
		}
		if err := h.runNFT(h.banScriptLocked(keys)); err != nil {
			h.lastErr = err.Error()
			return err
		}
		return nil
	}
	for _, k := range keys {
		_ = h.runNFT(fmt.Sprintf("delete element inet %s %s { %s }\n", shield.Table, setFor(k), k))
	}
	return nil
}

func setFor(k string) string {
	if p, err := netip.ParsePrefix(k); err == nil && !p.Addr().Is4() {
		return "banned6"
	}
	return "banned4"
}

func (h *helper) gcLocked() {
	now := time.Now().Unix()
	for k, until := range h.bans {
		if until <= now {
			delete(h.bans, k)
		}
	}
}

func (h *helper) expireLoop() {
	t := time.NewTicker(5 * time.Minute)
	for range t.C {
		h.mu.Lock()
		before := len(h.bans)
		h.gcLocked()
		if len(h.bans) != before {
			h.saveLocked()
		}
		h.mu.Unlock()
	}
}

// ---------------------------------------------------------------- state

func (h *helper) load() {
	data, err := os.ReadFile(h.statePath)
	if err != nil {
		return
	}
	var p persisted
	if err := json.Unmarshal(data, &p); err != nil {
		log.Printf("shield: ignoring unreadable state: %v", err)
		return
	}
	if err := p.Config.Validate(); err != nil {
		log.Printf("shield: ignoring invalid saved config: %v", err)
		return
	}
	h.cfg = p.Config
	for k, v := range p.Bans {
		if pr, err := shield.ParsePrefix(k); err == nil && len(h.bans) < maxBans {
			h.bans[pr.String()] = v
		}
	}
	h.gcLocked()
}

func (h *helper) saveLocked() {
	data, err := json.Marshal(persisted{Config: h.cfg, Bans: h.bans})
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(h.statePath), 0o700); err != nil {
		log.Printf("shield: save: %v", err)
		return
	}
	tmp := h.statePath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		log.Printf("shield: save: %v", err)
		return
	}
	if err := os.Rename(tmp, h.statePath); err != nil {
		log.Printf("shield: save: %v", err)
	}
}

// ---------------------------------------------------------------- status

func (h *helper) status() (*shield.Status, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.statusOut != nil && time.Since(h.statusAt) < 3*time.Second {
		return h.statusOut, nil
	}
	cfg := h.cfg
	st := &shield.Status{Enabled: cfg.Enabled, Mode: cfg.Mode, AppliedAt: h.appliedAt, LastError: h.lastErr, Counters: map[string]shield.Count{}, Config: &cfg}
	if st.Mode == "" {
		st.Mode = shield.ModeNormal
	}
	if h.applied {
		if counters, sets, err := h.readTable(); err == nil {
			st.Applied = true
			st.Counters = counters
			st.Banned = sets["banned4"] + sets["banned6"]
			for _, s := range []string{"syn4", "syn6", "csyn4", "csyn6", "udp4", "udp6"} {
				st.Tracking += sets[s]
			}
		} else {
			st.LastError = err.Error()
		}
	}
	st.Conntrack = readInt("/proc/sys/net/netfilter/nf_conntrack_count")
	st.ConnMax = readInt("/proc/sys/net/netfilter/nf_conntrack_max")
	tcpExt := readNetstat()
	st.SynCookie = tcpExt["SyncookiesSent"]
	st.Overflows = tcpExt["ListenOverflows"]
	h.statusOut, h.statusAt = st, time.Now()
	return st, nil
}

// readTable lists the table once (JSON) and returns counters and set sizes.
func (h *helper) readTable() (map[string]shield.Count, map[string]int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, h.nft, "-j", "list", "table", "inet", shield.Table).Output()
	if err != nil {
		return nil, nil, fmt.Errorf("nft list: %v", err)
	}
	var doc struct {
		Nftables []map[string]json.RawMessage `json:"nftables"`
	}
	if err := json.Unmarshal(out, &doc); err != nil {
		return nil, nil, err
	}
	counters := map[string]shield.Count{}
	sets := map[string]int{}
	for _, obj := range doc.Nftables {
		if raw, ok := obj["counter"]; ok {
			var c struct {
				Name    string `json:"name"`
				Packets uint64 `json:"packets"`
				Bytes   uint64 `json:"bytes"`
			}
			if json.Unmarshal(raw, &c) == nil {
				counters[c.Name] = shield.Count{Packets: c.Packets, Bytes: c.Bytes}
			}
		}
		if raw, ok := obj["set"]; ok {
			var s struct {
				Name string            `json:"name"`
				Elem []json.RawMessage `json:"elem"`
			}
			if json.Unmarshal(raw, &s) == nil {
				sets[s.Name] = len(s.Elem)
			}
		}
	}
	return counters, sets, nil
}

func readInt(path string) int {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	return n
}

func readNetstat() map[string]uint64 {
	out := map[string]uint64{}
	b, err := os.ReadFile("/proc/net/netstat")
	if err != nil {
		return out
	}
	lines := strings.Split(string(b), "\n")
	for i := 0; i+1 < len(lines); i += 2 {
		keys, vals := strings.Fields(lines[i]), strings.Fields(lines[i+1])
		if len(keys) == 0 || keys[0] != "TcpExt:" || len(keys) != len(vals) {
			continue
		}
		for j := 1; j < len(keys); j++ {
			if v, err := strconv.ParseUint(vals[j], 10, 64); err == nil {
				out[keys[j]] = v
			}
		}
	}
	return out
}
