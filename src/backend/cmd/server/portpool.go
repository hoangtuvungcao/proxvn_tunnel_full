package main

import (
	"bufio"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// portPool hands out public ports for TCP/UDP tunnels.
//
// Design goals:
//   - Random allocation inside [start, end] so ports are not predictable and
//     load spreads evenly.
//   - Never hand out a port that another service on the host is using: ports
//     listed in PORT_EXCLUDE, the server's own ports, and anything currently
//     bound on the machine (detected from /proc/net and by an actual bind)
//     are skipped automatically.
//   - The caller binds the port while holding the allocation, so there is no
//     race between "port looks free" and "listener opened".
type portPool struct {
	mu        sync.Mutex
	start     int
	end       int
	excluded  map[int]struct{}  // static exclusions (config + own ports)
	owners    map[int]string    // port -> client key holding it (active or reserved)
	busyUntil map[int]time.Time // ports found busy on the host; skipped until expiry
}

// portRange is an inclusive range of ports.
type portRange struct{ lo, hi int }

const busyRecheckAfter = 10 * time.Minute

var errPoolExhausted = errors.New("public port pool exhausted")

func newPortPool(start, end int, exclude []portRange) *portPool {
	if start < 1 {
		start = 1
	}
	if end > 65535 {
		end = 65535
	}
	if end < start {
		start, end = end, start
	}
	p := &portPool{
		start:     start,
		end:       end,
		excluded:  make(map[int]struct{}),
		owners:    make(map[int]string),
		busyUntil: make(map[int]time.Time),
	}
	for _, r := range exclude {
		for port := r.lo; port <= r.hi; port++ {
			if port >= start && port <= end {
				p.excluded[port] = struct{}{}
			}
		}
	}
	return p
}

// parsePortRanges parses "3000,8080-8090, 18787" into ranges. Invalid tokens
// are reported but do not abort parsing.
func parsePortRanges(spec string) ([]portRange, []string) {
	var out []portRange
	var bad []string
	for _, tok := range strings.FieldsFunc(spec, func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			continue
		}
		lo, hi := tok, tok
		if i := strings.IndexByte(tok, '-'); i > 0 {
			lo, hi = tok[:i], tok[i+1:]
		}
		a, err1 := strconv.Atoi(strings.TrimSpace(lo))
		b, err2 := strconv.Atoi(strings.TrimSpace(hi))
		if err1 != nil || err2 != nil || a < 1 || b > 65535 || a > b {
			bad = append(bad, tok)
			continue
		}
		out = append(out, portRange{a, b})
	}
	return out, bad
}

func (p *portPool) inRange(port int) bool { return port >= p.start && port <= p.end }

func (p *portPool) isExcluded(port int) bool {
	_, ok := p.excluded[port]
	return ok
}

// candidateOK reports whether a port may be tried for a new allocation.
// Must be called with p.mu held.
func (p *portPool) candidateOK(port int, now time.Time, hostBusy map[int]struct{}) bool {
	if !p.inRange(port) || p.isExcluded(port) {
		return false
	}
	if _, taken := p.owners[port]; taken {
		return false
	}
	if until, busy := p.busyUntil[port]; busy {
		if now.Before(until) {
			return false
		}
		delete(p.busyUntil, port)
	}
	if _, busy := hostBusy[port]; busy {
		p.busyUntil[port] = now.Add(busyRecheckAfter)
		return false
	}
	return true
}

// allocate picks a port for key and calls bind on it. bind must open the
// listener and return nil on success. preferred (if > 0) is tried first;
// reservedByOther lets the caller veto ports reserved in persistent storage.
// The pool lock is held during bind so two clients can never race on a port.
func (p *portPool) allocate(key string, preferred int, reservedByOther func(int) bool, bind func(int) error) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	now := time.Now()
	hostBusy := listeningPortsOnHost()

	try := func(port int) bool {
		if err := bind(port); err != nil {
			// Something else on the host owns it (or it is not bindable):
			// remember and skip it for a while.
			p.busyUntil[port] = now.Add(busyRecheckAfter)
			return false
		}
		p.owners[port] = key
		return true
	}

	// 1) Preferred port: either already held by this key (reconnect within
	// the reservation window) or simply free.
	if preferred > 0 && p.inRange(preferred) && !p.isExcluded(preferred) {
		owner, held := p.owners[preferred]
		switch {
		case held && owner == key:
			delete(p.owners, preferred) // re-acquire below
			if try(preferred) {
				return preferred, nil
			}
		case !held && (reservedByOther == nil || !reservedByOther(preferred)):
			if _, busy := hostBusy[preferred]; !busy && try(preferred) {
				return preferred, nil
			}
		}
	}

	size := p.end - p.start + 1

	// 2) Random probing: cheap and spreads ports across the range.
	for i := 0; i < 64; i++ {
		port := p.start + rand.IntN(size) // #nosec G404 -- load distribution only; public port numbers are not secrets.
		if !p.candidateOK(port, now, hostBusy) {
			continue
		}
		if reservedByOther != nil && reservedByOther(port) {
			continue
		}
		if try(port) {
			return port, nil
		}
	}

	// 3) Full scan from a random offset so we still find the last free ports.
	offset := rand.IntN(size) // #nosec G404 -- scan order only; public port numbers are not secrets.
	for i := 0; i < size; i++ {
		port := p.start + (offset+i)%size
		if !p.candidateOK(port, now, hostBusy) {
			continue
		}
		if reservedByOther != nil && reservedByOther(port) {
			continue
		}
		if try(port) {
			return port, nil
		}
	}
	return 0, errPoolExhausted
}

// release returns a port to the pool. If key is non-empty the port is only
// released when it is still owned by that key.
func (p *portPool) release(port int, key string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	owner, ok := p.owners[port]
	if !ok {
		return
	}
	if key != "" && owner != key {
		return
	}
	delete(p.owners, port)
}

type portPoolStats struct {
	Start         int    `json:"start"`
	End           int    `json:"end"`
	Total         int    `json:"total"`
	Excluded      int    `json:"excluded"`
	ExcludedList  string `json:"excluded_list"`
	InUse         int    `json:"in_use"`
	HostBusy      int    `json:"host_busy"`
	HostBusyPorts []int  `json:"host_busy_ports"`
	Available     int    `json:"available"`
}

func (p *portPool) stats() portPoolStats {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	hostBusy := listeningPortsOnHost()
	busySet := make(map[int]struct{})
	for port, until := range p.busyUntil {
		if now.Before(until) {
			busySet[port] = struct{}{}
		}
	}
	for port := range hostBusy {
		if p.inRange(port) && !p.isExcluded(port) {
			if _, mine := p.owners[port]; !mine {
				busySet[port] = struct{}{}
			}
		}
	}
	busy := make([]int, 0, len(busySet))
	for port := range busySet {
		if _, mine := p.owners[port]; !mine {
			busy = append(busy, port)
		}
	}
	sort.Ints(busy)
	total := p.end - p.start + 1
	st := portPoolStats{
		Start:         p.start,
		End:           p.end,
		Total:         total,
		Excluded:      len(p.excluded),
		ExcludedList:  compressPorts(p.excluded),
		InUse:         len(p.owners),
		HostBusy:      len(busy),
		HostBusyPorts: busy,
	}
	st.Available = total - st.Excluded - st.InUse - st.HostBusy
	if st.Available < 0 {
		st.Available = 0
	}
	if len(st.HostBusyPorts) > 200 {
		st.HostBusyPorts = st.HostBusyPorts[:200]
	}
	return st
}

// compressPorts renders a set of ports as "3000, 8080-8090".
func compressPorts(set map[int]struct{}) string {
	if len(set) == 0 {
		return ""
	}
	ports := make([]int, 0, len(set))
	for p := range set {
		ports = append(ports, p)
	}
	sort.Ints(ports)
	var parts []string
	lo, prev := ports[0], ports[0]
	flush := func() {
		if lo == prev {
			parts = append(parts, strconv.Itoa(lo))
		} else {
			parts = append(parts, fmt.Sprintf("%d-%d", lo, prev))
		}
	}
	for _, p := range ports[1:] {
		if p == prev+1 {
			prev = p
			continue
		}
		flush()
		lo, prev = p, p
	}
	flush()
	return strings.Join(parts, ", ")
}

// listeningPortsOnHost returns local ports that are currently bound by any
// process on this machine (TCP LISTEN sockets and bound UDP sockets), read
// from /proc/net. On non-Linux systems it returns an empty set and the pool
// relies on the bind check alone.
func listeningPortsOnHost() map[int]struct{} {
	out := make(map[int]struct{})
	for _, f := range []struct {
		path      string
		listenTCP bool
	}{
		{"/proc/net/tcp", true}, {"/proc/net/tcp6", true},
		{"/proc/net/udp", false}, {"/proc/net/udp6", false},
	} {
		readProcNet(f.path, f.listenTCP, out)
	}
	return out
}

func readProcNet(path string, tcp bool, out map[int]struct{}) {
	fh, err := os.Open(path) // #nosec G304 -- fixed /proc paths
	if err != nil {
		return
	}
	defer fh.Close()
	sc := bufio.NewScanner(fh)
	sc.Buffer(make([]byte, 0, 4096), 1<<20)
	first := true
	for sc.Scan() {
		if first {
			first = false
			continue
		}
		fields := strings.Fields(sc.Text())
		if len(fields) < 4 {
			continue
		}
		// fields[1] = local_address "0100007F:1F90", fields[3] = state
		if tcp && fields[3] != "0A" { // 0A = TCP_LISTEN
			continue
		}
		if !tcp && fields[2] != "00000000:0000" && !strings.HasSuffix(fields[2], ":0000") {
			// Connected UDP sockets (non-zero remote) are ephemeral client
			// sockets, not services; skip them.
			continue
		}
		i := strings.LastIndexByte(fields[1], ':')
		if i < 0 {
			continue
		}
		port, err := strconv.ParseUint(fields[1][i+1:], 16, 16)
		if err == nil && port > 0 {
			out[int(port)] = struct{}{}
		}
	}
}

// bindTCP / bindUDP open public listeners on all interfaces.
func bindTCP(port int) (net.Listener, error) {
	return net.Listen("tcp", fmt.Sprintf(":%d", port))
}

func bindUDP(port int) (*net.UDPConn, error) {
	return net.ListenUDP("udp", &net.UDPAddr{Port: port})
}

// foreignPorts lists ports inside the public range that tunnels must never
// get: static exclusions plus ports another process on the host is using.
// The L4 shield leaves them alone so it never limits someone else's service.
func (p *portPool) foreignPorts(max int) []int {
	hostBusy := listeningPortsOnHost()
	p.mu.Lock()
	defer p.mu.Unlock()
	seen := make(map[int]struct{}, len(p.excluded))
	for port := range p.excluded {
		seen[port] = struct{}{}
	}
	for port := range hostBusy {
		if !p.inRange(port) {
			continue
		}
		if _, mine := p.owners[port]; !mine {
			seen[port] = struct{}{}
		}
	}
	out := make([]int, 0, len(seen))
	for port := range seen {
		out = append(out, port)
	}
	sort.Ints(out)
	if len(out) > max {
		out = out[:max]
	}
	return out
}

// pickFree returns a currently free port without binding it (for fixed
// ports handed out ahead of the first connection).
func (p *portPool) pickFree(skip func(int) bool) (int, bool) {
	hostBusy := listeningPortsOnHost()
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	size := p.end - p.start + 1
	offset := rand.IntN(size) // #nosec G404 -- spread only; port numbers are public.
	for i := 0; i < size; i++ {
		port := p.start + (offset+i)%size
		if !p.candidateOK(port, now, hostBusy) || (skip != nil && skip(port)) {
			continue
		}
		return port, true
	}
	return 0, false
}
