package main

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"math"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"strconv"
	"strings"
	"sync"
	"time"

	"proxvn/backend/internal/config"
	"proxvn/backend/internal/database"
	"proxvn/backend/internal/models"
	"proxvn/backend/internal/tunnel"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/time/rate"
)

// Address reservations: how long a disconnected client keeps its public
// port / subdomain. Account users get a much longer window.
const (
	reservationTTL        = 10 * time.Minute
	accountReservationTTL = 24 * time.Hour
)

func ttlFor(c *clientSession) time.Duration {
	if c.userID != "" {
		return accountReservationTTL
	}
	return reservationTTL
}

// persistReservations periodically records the address of every live session
// in the reservation store. If the server crashes (no graceful shutdown), the
// store already holds fresh reservations, so reconnecting clients get exactly
// the same port / subdomain after the restart.
func (s *server) persistReservations(every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for range t.C {
		s.clientsMu.RLock()
		live := make([]*clientSession, 0, len(s.clients))
		for _, c := range s.clients {
			if c.key != "" && !c.ephemeral && (c.publicPort > 0 || c.subdomain != "") {
				live = append(live, c)
			}
		}
		s.clientsMu.RUnlock()
		for _, c := range live {
			if c.publicPort > 0 {
				_ = s.reservations.ReservePort(c.key, c.publicPort, ttlFor(c))
			}
			if c.protocol == "http" && c.subdomain != "" {
				_ = s.reservations.ReserveSubdomain(c.key, c.subdomain, ttlFor(c))
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Port pool wiring
// ---------------------------------------------------------------------------

func (s *server) buildPortPool() *portPool {
	start, end := s.cfg.Server.PublicPortStart, s.cfg.Server.PublicPortEnd
	if start <= 0 {
		start = publicPortStart
	}
	if end <= 0 {
		end = publicPortEnd
	}
	exclude, bad := parsePortRanges(s.cfg.Server.PortExclude)
	if len(bad) > 0 {
		log.Printf("[ports] ignoring invalid PORT_EXCLUDE entries: %v", bad)
	}
	// Never hand out the server's own ports.
	own := []int{s.listenPort, s.listenPort + 1, s.cfg.Server.HTTPPort, 80, 443}
	if _, p, err := net.SplitHostPort(s.cfg.Server.HTTPPlainAddr); err == nil {
		if n, err := strconv.Atoi(p); err == nil {
			own = append(own, n)
		}
	}
	for _, p := range own {
		if p > 0 {
			exclude = append(exclude, portRange{p, p})
		}
	}
	pool := newPortPool(start, end, exclude)
	st := pool.stats()
	log.Printf("[ports] public range %d-%d (%d ports), excluded: [%s], busy on host now: %d",
		st.Start, st.End, st.Total, st.ExcludedList, st.HostBusy)
	return pool
}

// allocatePublicPort picks and binds a public port for a TCP/UDP session.
func (s *server) allocatePublicPort(session *clientSession, requested int) (int, error) {
	reservedByOther := func(port int) bool {
		other, err := s.reservations.IsPortReservedByOther(port, session.key)
		return err != nil || other
	}
	if requested == 0 {
		if p, ok, err := s.reservations.GetReservedPort(session.key); err == nil && ok {
			requested = p
		}
	}
	port, err := s.ports.allocate(session.key, requested, reservedByOther, func(port int) error {
		if session.protocol == "udp" {
			pc, err := bindUDP(port)
			if err != nil {
				return err
			}
			session.mu.Lock()
			session.publicUDPConn = pc
			session.mu.Unlock()
			return nil
		}
		ln, err := bindTCP(port)
		if err != nil {
			return err
		}
		session.mu.Lock()
		session.publicListener = ln
		session.mu.Unlock()
		return nil
	})
	if err != nil {
		return 0, err
	}
	if port == requested {
		_ = s.reservations.DeleteReservation(session.key)
	}
	return port, nil
}

// releasePort frees a port whose reservation expired, unless a live session
// is using it again.
func (s *server) releasePort(port int) {
	s.clientsMu.RLock()
	for _, c := range s.clients {
		if c.publicPort == port {
			s.clientsMu.RUnlock()
			return
		}
	}
	s.clientsMu.RUnlock()
	s.ports.release(port, "")
}

// ---------------------------------------------------------------------------
// Abuse control: IP blocklist & visitor limits
// ---------------------------------------------------------------------------

// Blocking is exact-address policy. Keep it separate from /64 rate budgets.
func canonicalBlockIP(ip string) string {
	addr, err := netip.ParseAddr(strings.TrimSpace(ip))
	if err != nil {
		return ""
	}
	return addr.Unmap().WithZone("").String()
}

func (s *server) isBlocked(ip string) (time.Time, string, bool) {
	ip = canonicalBlockIP(ip)
	s.blockMu.Lock()
	defer s.blockMu.Unlock()
	b, ok := s.blocked[ip]
	if !ok {
		return time.Time{}, "", false
	}
	if time.Now().After(b.Until) {
		delete(s.blocked, ip)
		return time.Time{}, "", false
	}
	return b.Until, b.Reason, true
}

const maxBlockedIPs = 16384

// compactMap shrinks a map's underlying bucket allocation after traffic spikes
// clear many entries, letting the GC reclaim unused bucket arrays.
func compactMap[K comparable, V any](m map[K]V, deleted int) map[K]V {
	if m == nil {
		return nil
	}
	if len(m) == 0 {
		return make(map[K]V)
	}
	if deleted >= 128 && len(m)*4 <= deleted {
		shrunk := make(map[K]V, len(m))
		for k, v := range m {
			shrunk[k] = v
		}
		return shrunk
	}
	return m
}

func (s *server) blockIP(ip string, d time.Duration, reason string) {
	ip = canonicalBlockIP(ip)
	if ip == "" || d <= 0 {
		return
	}
	now := time.Now()
	s.blockMu.Lock()
	if s.blocked == nil {
		s.blocked = make(map[string]blockEntry)
	}
	if _, exists := s.blocked[ip]; !exists && len(s.blocked) >= maxBlockedIPs {
		deleted := 0
		for k, b := range s.blocked {
			if !now.Before(b.Until) {
				delete(s.blocked, k)
				deleted++
			}
		}
		s.blocked = compactMap(s.blocked, deleted)
		if len(s.blocked) >= maxBlockedIPs {
			s.blockMu.Unlock()
			return
		}
	}
	s.blocked[ip] = blockEntry{Until: now.Add(d), Reason: reason}
	s.blockMu.Unlock()
	s.persistBlocks()
	events().add(serverEvent{Kind: "ip_block", IP: ip, Message: fmt.Sprintf("%s · %s", reason, d.Round(time.Minute))})
}

func (s *server) cleanupBlocks() {
	now := time.Now()
	deleted := 0
	s.blockMu.Lock()
	for ip, b := range s.blocked {
		if !now.Before(b.Until) {
			delete(s.blocked, ip)
			deleted++
		}
	}
	if deleted > 0 {
		s.blocked = compactMap(s.blocked, deleted)
	}
	s.blockMu.Unlock()
	if deleted > 0 {
		s.persistBlocks()
	}
}

func (s *server) unblockIP(ip string) {
	ip = canonicalBlockIP(ip)
	s.blockMu.Lock()
	delete(s.blocked, ip)
	s.blockMu.Unlock()
	s.persistBlocks()
	events().add(serverEvent{Kind: "ip_unblock", IP: ip, Message: ip})
}

func (s *server) listBlocks() map[string]blockEntry {
	s.blockMu.Lock()
	defer s.blockMu.Unlock()
	out := make(map[string]blockEntry, len(s.blocked))
	now := time.Now()
	for ip, b := range s.blocked {
		if now.Before(b.Until) {
			out[ip] = b
		}
	}
	return out
}

func (s *server) persistBlocks() {
	if s.db == nil {
		return
	}
	_ = s.db.SetSetting("blocked_ips", s.listBlocks())
}

func (s *server) loadBlocks() {
	if s.db == nil {
		return
	}
	var m map[string]blockEntry
	if ok, _ := s.db.GetSetting("blocked_ips", &m); ok {
		s.blockMu.Lock()
		if s.blocked == nil {
			s.blocked = make(map[string]blockEntry)
		}
		for ip, b := range m {
			ip = canonicalBlockIP(ip)
			if ip != "" && time.Now().Before(b.Until) && b.Until.After(s.blocked[ip].Until) {
				s.blocked[ip] = b
			}
		}
		s.blockMu.Unlock()
	}
}

// kickClient disconnects a live tunnel by client ID.
func (s *server) kickClient(id string) (*clientSession, bool) {
	s.clientsMu.RLock()
	c := s.clients[id]
	s.clientsMu.RUnlock()
	if c == nil {
		return nil, false
	}
	if c.notify != nil {
		c.notify("This tunnel was stopped by an administrator.")
	} else if c.enc != nil {
		_ = c.enc.Encode(tunnel.Message{Type: "error", Error: "tunnel was stopped by an administrator"})
	}
	events().add(serverEvent{Kind: "tunnel_kick", IP: c.remoteIP, User: c.username, Tunnel: c.clientID, Message: tunnelLabel(c, s.httpBaseDomain())})
	c.Close()
	return c, true
}

type visitorLimiter struct {
	lim      *rate.Limiter
	lastSeen time.Time
}

const maxVisitorLimiters = 16384

// rateLimitKey groups IPv6 privacy addresses in one /64 and normalizes mapped
// IPv4 addresses so changing address notation cannot reset an abuse budget.
// Invalid identities share one key rather than creating attacker-defined state.
func rateLimitKey(ip string) string {
	addr, err := netip.ParseAddr(strings.TrimSpace(ip))
	if err != nil {
		return "invalid"
	}
	addr = addr.Unmap().WithZone("")
	if addr.Is6() {
		return netip.PrefixFrom(addr, 64).Masked().String()
	}
	return addr.String()
}

// allowVisitor protects every public HTTP route. At capacity, previously unseen
// clients are rejected until stale entries expire; active clients never lose
// their counters to an attacker's address churn.
func (s *server) allowVisitor(ip string) bool {
	if _, _, blocked := s.isBlocked(ip); blocked {
		return false
	}
	key := rateLimitKey(ip)
	s.visitorMu.Lock()
	defer s.visitorMu.Unlock()
	v, ok := s.visitorLimiters[key]
	if !ok {
		if len(s.visitorLimiters) >= maxVisitorLimiters {
			return false
		}
		rps, burst := 10, 20
		if s.cfg != nil {
			if s.cfg.RateLimit.RPS > 0 {
				rps = s.cfg.RateLimit.RPS
			}
			if s.cfg.RateLimit.Burst > 0 {
				burst = s.cfg.RateLimit.Burst
			}
		}
		v = &visitorLimiter{lim: rate.NewLimiter(rate.Limit(rps), burst)}
		if s.visitorLimiters == nil {
			s.visitorLimiters = make(map[string]*visitorLimiter)
		}
		s.visitorLimiters[key] = v
	}
	v.lastSeen = time.Now()
	return v.lim.Allow()
}

func (s *server) cleanupVisitors() {
	cutoff := time.Now().Add(-10 * time.Minute)
	deleted := 0
	s.visitorMu.Lock()
	for ip, v := range s.visitorLimiters {
		if v.lastSeen.Before(cutoff) {
			delete(s.visitorLimiters, ip)
			deleted++
		}
	}
	if deleted > 0 {
		s.visitorLimiters = compactMap(s.visitorLimiters, deleted)
	}
	s.visitorMu.Unlock()
}

// ---------------------------------------------------------------------------
// Runtime / bootstrap helpers
// ---------------------------------------------------------------------------

// tuneRuntime sets GC parameters. GOGC=100 (Go default) costs far less CPU
// than the previous 50; a soft memory limit keeps RSS bounded instead.
func tuneRuntime() {
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(100)
	}
	if os.Getenv("GOMEMLIMIT") != "" {
		// #nosec G706 -- %q escapes control characters in this operator-configured environment value.
		log.Printf("[runtime] GOMEMLIMIT=%q (from env)", os.Getenv("GOMEMLIMIT"))
		return
	}
	limit := int64(768 << 20)
	if mb, err := strconv.Atoi(os.Getenv("MEMORY_LIMIT_MB")); err == nil && mb > 0 {
		limit = int64(mb) << 20
	} else if cg := cgroupMemoryMax(); cg > 0 {
		limit = cg * 80 / 100
	}
	debug.SetMemoryLimit(limit)
	log.Printf("[runtime] GOMAXPROCS=%d, soft memory limit %d MiB", runtime.GOMAXPROCS(0), limit>>20)
}

func cgroupMemoryMax() int64 {
	b, err := os.ReadFile("/sys/fs/cgroup/memory.max")
	if err != nil {
		return 0
	}
	v := strings.TrimSpace(string(b))
	if v == "max" {
		return 0
	}
	n, _ := strconv.ParseInt(v, 10, 64)
	return n
}

// ensureJWTSecret replaces an empty/default secret with a random one that is
// persisted in DATA_DIR so tokens survive restarts.
func ensureJWTSecret(current, dataDir string) string {
	if current != "" && !strings.Contains(strings.ToLower(current), "change") && len(current) >= 16 {
		return current
	}
	path := filepath.Join(dataDir, "jwt.secret")
	// DATA_DIR is operator configuration; no HTTP or tunnel input reaches this path.
	// #nosec G304 -- Read the server-owned secret from the configured data directory.
	if b, err := os.ReadFile(path); err == nil && len(strings.TrimSpace(string(b))) >= 32 {
		return strings.TrimSpace(string(b))
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		log.Fatalf("[auth] cannot generate JWT secret securely: %v", err)
	}
	secret := hex.EncodeToString(buf)
	if err := os.WriteFile(path, []byte(secret), 0o600); err != nil {
		log.Printf("[auth] cannot persist JWT secret: %v", err)
	}
	log.Printf("[auth] JWT_SECRET not set — generated a random one in %s", path)
	return secret
}

func seedAdmin(db *database.Database, cfg *config.Config) {
	users, _ := db.GetAllUsers()
	if len(users) > 0 {
		return
	}
	adminUser := cfg.Auth.AdminUsername
	if adminUser == "" {
		adminUser = "admin"
	}
	adminPass := cfg.Auth.AdminPassword
	generated := false
	if adminPass == "" || adminPass == "admin123" {
		buf := make([]byte, 9)
		_, _ = rand.Read(buf)
		adminPass = hex.EncodeToString(buf)
		generated = true
	}
	hashed, _ := bcrypt.GenerateFromPassword([]byte(adminPass), bcrypt.DefaultCost)
	admin := &models.User{
		ID:       uuid.New(),
		Username: adminUser,
		Email:    adminUser + "@localhost",
		Password: string(hashed),
		Role:     models.UserRoleAdmin,
		APIKey:   database.NewAPIKey(),
	}
	if err := db.CreateUser(admin); err != nil {
		log.Printf("[database] Failed to create admin: %v", err)
		return
	}
	if generated {
		path := filepath.Join(cfg.Server.DataDir, "admin-password.txt")
		_ = os.WriteFile(path, []byte(fmt.Sprintf("username: %s\npassword: %s\n", adminUser, adminPass)), 0o600)
		log.Printf("[database] Created admin '%s' with a random password — saved in %s (change it after login)", adminUser, path)
	} else {
		log.Printf("[database] Created admin '%s' from ADMIN_PASSWORD", adminUser)
	}
}

func sanitizeClientID(id string) string {
	id = strings.TrimSpace(id)
	var b strings.Builder
	for _, r := range id {
		if b.Len() >= 48 {
			break
		}
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		case r == ' ':
			b.WriteRune('-')
		}
	}
	return b.String()
}

func isLoopbackIP(ip string) bool {
	p := net.ParseIP(ip)
	return p != nil && p.IsLoopback()
}

func humanBytes(n uint64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := uint64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

// ---------------------------------------------------------------------------
// System metrics sampler (Linux /proc; zero values elsewhere)
// ---------------------------------------------------------------------------

type systemSnapshot struct {
	CPUPercent     float64 `json:"cpu_percent"`
	ProcCPUPercent float64 `json:"proc_cpu_percent"`
	Load1          float64 `json:"load1"`
	Load5          float64 `json:"load5"`
	Load15         float64 `json:"load15"`
	MemTotal       uint64  `json:"mem_total"`
	MemAvailable   uint64  `json:"mem_available"`
	ProcRSS        uint64  `json:"proc_rss"`
	HeapAlloc      uint64  `json:"heap_alloc"`
	HeapSys        uint64  `json:"heap_sys"`
	NumGC          uint32  `json:"num_gc"`
	Goroutines     int     `json:"goroutines"`
	OpenFDs        int     `json:"open_fds"`
	NumCPU         int     `json:"num_cpu"`
	HostUptime     float64 `json:"host_uptime"`
	DiskTotal      uint64  `json:"disk_total"`
	DiskFree       uint64  `json:"disk_free"`
	GoVersion      string  `json:"go_version"`
	SampledAt      int64   `json:"sampled_at"`
}

type systemSampler struct {
	mu       sync.RWMutex
	snap     systemSnapshot
	lastIdle uint64
	lastTot  uint64
	lastProc uint64
	lastAt   time.Time
}

func newSystemSampler(every time.Duration) *systemSampler {
	ss := &systemSampler{}
	ss.sample()
	go func() {
		t := time.NewTicker(every)
		defer t.Stop()
		for range t.C {
			ss.sample()
		}
	}()
	return ss
}

func (ss *systemSampler) get() systemSnapshot {
	ss.mu.RLock()
	defer ss.mu.RUnlock()
	return ss.snap
}

func (ss *systemSampler) sample() {
	var snap systemSnapshot
	snap.NumCPU = runtime.NumCPU()
	snap.Goroutines = runtime.NumGoroutine()
	snap.GoVersion = runtime.Version()
	snap.SampledAt = time.Now().Unix()

	// Sample runtime/metrics without triggering a stop-the-world MemStats pause.
	samples := [3]metrics.Sample{
		{Name: "/memory/classes/heap/objects:bytes"},
		{Name: "/memory/classes/total:bytes"},
		{Name: "/gc/cycles/total:gc-cycles"},
	}
	metrics.Read(samples[:])
	if samples[0].Value.Kind() == metrics.KindUint64 {
		snap.HeapAlloc = samples[0].Value.Uint64()
	}
	if samples[1].Value.Kind() == metrics.KindUint64 {
		snap.HeapSys = samples[1].Value.Uint64()
	}
	if samples[2].Value.Kind() == metrics.KindUint64 {
		snap.NumGC = math.MaxUint32
		if n := samples[2].Value.Uint64(); n <= math.MaxUint32 {
			snap.NumGC = uint32(n)
		}
	}

	if b, err := os.ReadFile("/proc/loadavg"); err == nil {
		f := strings.Fields(string(b))
		if len(f) >= 3 {
			snap.Load1, _ = strconv.ParseFloat(f[0], 64)
			snap.Load5, _ = strconv.ParseFloat(f[1], 64)
			snap.Load15, _ = strconv.ParseFloat(f[2], 64)
		}
	}
	if b, err := os.ReadFile("/proc/uptime"); err == nil {
		if f := strings.Fields(string(b)); len(f) > 0 {
			snap.HostUptime, _ = strconv.ParseFloat(f[0], 64)
		}
	}
	if fh, err := os.Open("/proc/meminfo"); err == nil {
		sc := bufio.NewScanner(fh)
		for sc.Scan() {
			f := strings.Fields(sc.Text())
			if len(f) < 2 {
				continue
			}
			v, _ := strconv.ParseUint(f[1], 10, 64)
			switch f[0] {
			case "MemTotal:":
				snap.MemTotal = v * 1024
			case "MemAvailable:":
				snap.MemAvailable = v * 1024
			}
		}
		fh.Close()
	}
	if b, err := os.ReadFile("/proc/self/status"); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(line, "VmRSS:") {
				f := strings.Fields(line)
				if len(f) >= 2 {
					v, _ := strconv.ParseUint(f[1], 10, 64)
					snap.ProcRSS = v * 1024
				}
			}
		}
	}
	if entries, err := os.ReadDir("/proc/self/fd"); err == nil {
		snap.OpenFDs = len(entries)
	}
	snap.DiskTotal, snap.DiskFree = diskUsage(".")

	// CPU usage from /proc/stat and /proc/self/stat deltas.
	now := time.Now()
	var idle, total, proc uint64
	if b, err := os.ReadFile("/proc/stat"); err == nil {
		line := strings.SplitN(string(b), "\n", 2)[0]
		f := strings.Fields(line)
		for i, v := range f[1:] {
			n, _ := strconv.ParseUint(v, 10, 64)
			total += n
			if i == 3 || i == 4 { // idle + iowait
				idle += n
			}
		}
	}
	if b, err := os.ReadFile("/proc/self/stat"); err == nil {
		s := string(b)
		if i := strings.LastIndexByte(s, ')'); i > 0 {
			f := strings.Fields(s[i+1:])
			if len(f) > 13 {
				u, _ := strconv.ParseUint(f[11], 10, 64)
				k, _ := strconv.ParseUint(f[12], 10, 64)
				proc = u + k
			}
		}
	}

	ss.mu.Lock()
	if ss.lastTot > 0 && total > ss.lastTot {
		dt := float64(total - ss.lastTot)
		snap.CPUPercent = 100 * (1 - float64(idle-ss.lastIdle)/dt)
		elapsed := now.Sub(ss.lastAt).Seconds()
		if elapsed > 0 {
			// clock ticks are 100/s on Linux
			snap.ProcCPUPercent = 100 * float64(proc-ss.lastProc) / 100 / elapsed / float64(snap.NumCPU)
		}
	}
	ss.lastIdle, ss.lastTot, ss.lastProc, ss.lastAt = idle, total, proc, now
	ss.snap = snap
	ss.mu.Unlock()
}
