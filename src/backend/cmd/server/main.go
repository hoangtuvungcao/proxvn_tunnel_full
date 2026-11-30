package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"runtime/debug"
	"time"

	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"

	"proxvn/backend/internal/config"
	"proxvn/backend/internal/database"
	httpproxy "proxvn/backend/internal/http"
	"proxvn/backend/internal/pool"
	"proxvn/backend/internal/tunnel"

	"golang.org/x/time/rate"
)

const (
	defaultListenPort  = 8881
	publicPortStart    = 10000
	publicPortEnd      = 20000
	heartbeatInterval  = 5 * time.Second
	clientIdleTimeout  = 30 * time.Second // Faster cleanup (was 60)
	udpControlInterval = 2 * time.Second
	udpControlTimeout  = 6 * time.Second
	backendIdleTimeout = 5 * time.Second
	backendIdleRetries = 3

	// Performance limits
	maxConnections = 10000
	bufferSize     = 32768 // 32KB buffers
)

const (
	udpMsgHandshake byte = 1
	udpMsgData      byte = 2
	udpMsgClose     byte = 3
	udpMsgPing      byte = 4
	udpMsgPong      byte = 5
)

// debugServerUDP enables verbose logging of the inbound UDP data path.
const debugServerUDP = false

type server struct {
	listenPort int
	publicHost string // Public host/IP advertised to clients for TCP/UDP tunnels
	clients    map[string]*clientSession
	clientsMu  sync.RWMutex

	// Public port pool for TCP/UDP tunnels (random, skips host-busy ports)
	ports *portPool
	cfg   *config.Config

	// Reservation store for reconnecting clients (SQLite or Memory)
	reservations ReservationStore
	listener     net.Listener

	udpServer   *net.UDPConn
	udpMu       sync.Mutex
	udpSessions map[string]*udpServerSession
	// Last known UDP control address of each client, keyed by client key.
	// Needed so the server can push inbound (public→client) UDP packets even
	// before the client has sent any data for a given session.
	udpClientAddrs map[string]*net.UDPAddr
	httpServer     *http.Server
	proxyWaiting   map[string]chan net.Conn
	proxyMu        sync.Mutex
	httpProxy      *httpproxy.HTTPProxyServer
	httpRequests   map[string]chan *httpproxy.HTTPResponse
	httpReqMu      sync.Mutex

	// Rate limiting
	rateLimiters   map[string]*rateLimiter
	rateLimitersMu sync.Mutex

	// Connection limiting
	connSemaphore chan struct{}

	runtimeStart      time.Time
	totalConnections  uint64
	activeConnections int64
	totalBytesUp      uint64
	totalBytesDown    uint64

	throttleMu    sync.Mutex
	throttledLogs map[string]time.Time

	// Abuse control
	maxTunnelsPerIP int
	blockMu         sync.Mutex
	blocked         map[string]blockEntry // ip -> block info

	// Visitor rate limiting for HTTP tunnels
	visitorMu       sync.Mutex
	visitorLimiters map[string]*visitorLimiter

	sysStats *systemSampler
	db       *database.Database
	shutdown atomic.Bool
}

type blockEntry struct {
	Until  time.Time `json:"until"`
	Reason string    `json:"reason"`
}

type rateLimiter struct {
	registrations *rate.Limiter
	httpRequests  *rate.Limiter
	udpSessions   *rate.Limiter
	lastSeen      time.Time
}

type clientSession struct {
	server         *server // Reference to parent server for HTTP response handling
	conn           net.Conn
	enc            *jsonWriter
	dec            *jsonReader
	clientID       string
	key            string
	target         string
	protocol       string
	publicPort     int
	subdomain      string // For HTTP tunneling
	generation     int64  // Client generation ID to prevent ghost sessions
	state          *tunnel.StateMachine
	lastSeen       time.Time
	closeOnce      sync.Once
	done           chan struct{}
	mu             sync.Mutex
	bytesUp        uint64
	bytesDown      uint64
	remoteIP       string
	connectedAt    time.Time
	clientVersion  string
	userID         string // set when the client authenticated with an API key
	username       string
	udpSecret      []byte // Key for UDP encryption
	publicListener net.Listener
	publicUDPConn  *net.UDPConn // Public UDP listener for inbound (proto=udp) tunnels

	activeConnections int64
	totalConnections  uint64
}

type udpServerSession struct {
	id         string
	clientKey  string
	udpSecret  []byte // Key for UDP encryption
	conn       *net.UDPConn
	remoteAddr *net.UDPAddr
	clientAddr *net.UDPAddr // Client's public UDP address
	closeOnce  sync.Once
	closed     chan struct{}
	timer      *time.Timer
	idleCount  int

	// Inbound (public → client) session fields. When inbound is true the
	// session bridges an external UDP peer (extAddr) on the tunnel's public
	// port (publicConn) to the client; conn/remoteAddr are unused.
	inbound    bool
	publicConn *net.UDPConn
	extAddr    *net.UDPAddr
	lastActive time.Time
}

type jsonWriter struct {
	enc  *json.Encoder
	mu   sync.Mutex
	conn net.Conn // optional: enables write deadlines
}

type jsonReader struct {
	dec *json.Decoder
	mu  sync.Mutex
}

// Encode writes one control message. A write deadline guarantees that a
// stalled peer (full TCP window, dead link) can never block other senders
// forever — essential for long-running processes.
func (w *jsonWriter) Encode(msg tunnel.Message) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.conn != nil {
		_ = w.conn.SetWriteDeadline(time.Now().Add(15 * time.Second))
		defer func() { _ = w.conn.SetWriteDeadline(time.Time{}) }()
	}
	return w.enc.Encode(msg)
}

func (r *jsonReader) Decode(msg *tunnel.Message) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.dec.Decode(msg)
}

func main() {
	// Custom usage message with setup guide
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, `ProxVN Server %s — tunnel server cho HTTP, TCP, UDP và chia sẻ file

Cách dùng:
  proxvn-server [-port 8881]

Tham số:
`, tunnel.Version)
		flag.PrintDefaults()
		fmt.Fprint(os.Stderr, `
Cấu hình bằng biến môi trường hoặc file .env (xem .env.server.example):
  HTTP_DOMAIN        Domain cho HTTP tunnel, vd proxvn.io.vn  → https://<id>.proxvn.io.vn
  PUBLIC_HOST        Host/IP công khai hiển thị cho tunnel TCP/UDP
  PUBLIC_PORT_START  Dải port công khai (mặc định 10000-20000)
  PUBLIC_PORT_END
  PORT_EXCLUDE       Port/dải port không bao giờ cấp, vd "3000,18787,25000-25100"
                     (port đang được dịch vụ khác dùng sẽ tự động bị bỏ qua)
  DATA_DIR           Thư mục dữ liệu: chứng chỉ, DB, backup

Cổng mặc định:
  8881  Dashboard/API nội bộ (đặt DASHBOARD_BIND=127.0.0.1 khi chạy production)
  8882  Tunnel control (TLS) + UDP control
  443   HTTPS: website, console quản trị và mọi subdomain tunnel

Cài đặt nhanh trên Ubuntu/Debian:
  curl -fsSL https://proxvn.io.vn/install-server.sh | sudo bash

Tài liệu: https://proxvn.io.vn/docs/self-host
`)
	}

	portFlag := flag.Int("port", defaultListenPort, "Port cho Dashboard & API (Tunnel port = Port + 1)")
	flag.Parse()

	log.SetFlags(log.LstdFlags | log.Lmsgprefix)

	// Load configuration (.env + environment)
	cfg, err := config.Load()
	if err != nil {
		log.Printf("[server] Using defaults: %v", err)
		cfg = &config.Config{}
	}
	if cfg.Server.DataDir == "" {
		cfg.Server.DataDir = "."
	}
	_ = os.MkdirAll(cfg.Server.DataDir, 0o750)

	tuneRuntime()

	// JWT secret: never run with the well-known default.
	cfg.Auth.JWTSecret = ensureJWTSecret(cfg.Auth.JWTSecret, cfg.Server.DataDir)

	var db *database.Database
	if dbDSN := cfg.GetDatabaseDSN(); dbDSN != "" {
		db, err = database.NewDatabase(dbDSN)
		if err != nil {
			log.Printf("[database] Failed to init: %v (running without database)", err)
			db = nil
		} else {
			log.Printf("[database] SQLite3 initialized: %s", dbDSN)
			seedAdmin(db, cfg)
			if cfg.Backup.AutoBackup {
				db.StartMaintenance(filepath.Join(cfg.Server.DataDir, "backups"), cfg.Backup.BackupInterval, cfg.Backup.RetentionDays)
			}
		}
	}

	var resStore ReservationStore
	if db != nil {
		resStore = NewSQLiteReservationStore(db)
	} else {
		resStore = NewMemoryReservationStore()
	}

	srv := &server{
		listenPort:      *portFlag,
		publicHost:      resolvePublicHost(cfg.Server.PublicHost),
		clients:         make(map[string]*clientSession),
		reservations:    resStore,
		udpSessions:     make(map[string]*udpServerSession),
		udpClientAddrs:  make(map[string]*net.UDPAddr),
		proxyWaiting:    make(map[string]chan net.Conn),
		httpRequests:    make(map[string]chan *httpproxy.HTTPResponse),
		rateLimiters:    make(map[string]*rateLimiter),
		connSemaphore:   make(chan struct{}, maxConnections),
		cfg:             cfg,
		maxTunnelsPerIP: cfg.Server.MaxTunnelsPerIP,
		blocked:         make(map[string]blockEntry),
		visitorLimiters: make(map[string]*visitorLimiter),
		db:              db,
	}
	srv.runtimeStart = time.Now()
	srv.throttledLogs = make(map[string]time.Time)
	srv.ports = srv.buildPortPool()
	srv.sysStats = newSystemSampler(5 * time.Second)

	go srv.cleanupRateLimiters()
	go srv.persistReservations(2 * time.Minute)
	startReservationCleanupTicker(resStore, srv)

	// Site + API router (served on the dashboard port and in-process by the HTTPS proxy)
	site := srv.buildRouter(cfg, db)
	go srv.startDashboardListener(site)
	srv.initHTTPProxy(cfg, site)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-stop
		srv.Shutdown(db)
	}()

	if err := srv.run(); err != nil {
		log.Fatalf("[server] fatal error: %v", err)
	}
}

func (s *server) run() error {
	tunnelPort := s.listenPort + 1 // 8882 for tunnel control
	if err := s.startUDPServer(tunnelPort); err != nil {
		log.Printf("[tunnel] Failed to start UDP server: %v", err)
	}

	certFile, keyFile := s.cfg.TLS.CertFile, s.cfg.TLS.KeyFile
	if certFile == "" || certFile == "./server.crt" {
		certFile = filepath.Join(s.cfg.Server.DataDir, "server.crt")
		keyFile = filepath.Join(s.cfg.Server.DataDir, "server.key")
	}
	if err := generateSelfSignedCert(certFile, keyFile); err != nil {
		return fmt.Errorf("failed to prepare control certificate: %w", err)
	}
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return fmt.Errorf("failed to load key pair: %w", err)
	}
	if len(cert.Certificate) > 0 {
		sum := sha256.Sum256(cert.Certificate[0])
		log.Printf("[tunnel] Control certificate pin (sha256): %s", hex.EncodeToString(sum[:]))
	}
	tlsConfig := &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
	}

	listener, err := tls.Listen("tcp", fmt.Sprintf(":%d", tunnelPort), tlsConfig)
	if err != nil {
		return fmt.Errorf("failed to listen on tunnel port %d: %w", tunnelPort, err)
	}
	s.listener = listener
	defer listener.Close()

	log.Printf("[tunnel] Tunnel server listening on port %d (TLS)", tunnelPort)

	var backoff time.Duration
	for {
		conn, err := listener.Accept()
		if err != nil {
			if s.shutdown.Load() || errors.Is(err, net.ErrClosed) {
				return nil
			}
			// Avoid a hot loop on persistent errors (e.g. EMFILE).
			if backoff == 0 {
				backoff = 5 * time.Millisecond
			} else if backoff *= 2; backoff > time.Second {
				backoff = time.Second
			}
			s.logOnce(fmt.Sprintf("[server] accept error: %v; retrying in %v", err, backoff), "accept_err", 10*time.Second)
			time.Sleep(backoff)
			continue
		}
		backoff = 0

		select {
		case s.connSemaphore <- struct{}{}:
			go func() {
				defer func() { <-s.connSemaphore }()
				defer func() {
					if r := recover(); r != nil {
						log.Printf("[server] panic in connection handler: %v\n%s", r, debug.Stack())
						conn.Close()
					}
				}()
				s.handleConnection(conn)
			}()
		default:
			conn.Close()
			s.logOnce("[server] Connection limit reached, rejecting new connections", "conn_limit", 10*time.Second)
		}
	}
}

func generateSelfSignedCert(certFile, keyFile string) error {
	if _, err := tls.LoadX509KeyPair(certFile, keyFile); err == nil {
		return nil
	}
	if err := httpproxy.WriteSelfSignedCert(certFile, keyFile, []string{"proxvn-tunnel"}); err != nil {
		return err
	}
	log.Printf("[server] Generated control certificate: %s", certFile)
	return nil
}

func (s *server) startUDPServer(port int) error {
	addr, err := net.ResolveUDPAddr("udp", fmt.Sprintf(":%d", port))
	if err != nil {
		return err
	}

	conn, err := net.ListenUDP("udp", addr)
	if err != nil {
		return err
	}

	s.udpServer = conn
	_ = conn.SetReadBuffer(4 * 1024 * 1024)
	_ = conn.SetWriteBuffer(4 * 1024 * 1024)

	go s.readUDPControl()
	log.Printf("[tunnel] UDP server listening on port %d", port)
	return nil
}

func (s *server) handleConnection(conn net.Conn) {
	// Don't close immediately here, responsibility passed to handlers

	// The TLS handshake and the first message must arrive quickly; this stops
	// idle/slowloris connections from pinning connection slots.
	_ = conn.SetReadDeadline(time.Now().Add(15 * time.Second))

	br := bufio.NewReader(conn)
	if _, err := br.Peek(1); err != nil {
		if !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
			_ = err
		}
		conn.Close()
		return
	}

	dec := tunnel.NewDecoder(br)

	var msg tunnel.Message
	if err := dec.Decode(&msg); err != nil {
		if !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
			s.logOnce(fmt.Sprintf("[server] failed to decode handshake: %v", err), "handshake_decode", 10*time.Second)
		}
		conn.Close()
		return
	}
	_ = conn.SetReadDeadline(time.Time{})

	if msg.Type == "register" {
		// New client session
		session := &clientSession{
			server:      s, // Set parent server reference for HTTP response handling
			conn:        conn,
			enc:         &jsonWriter{enc: tunnel.NewEncoder(conn), conn: conn},
			dec:         &jsonReader{dec: dec}, // Pass the decoder with existing buffer state
			state:       tunnel.NewStateMachine(),
			lastSeen:    time.Now(),
			connectedAt: time.Now(),
			done:        make(chan struct{}),
		}

		// Capture client IP (strip port)
		host, _, _ := net.SplitHostPort(conn.RemoteAddr().String())
		session.remoteIP = host

		if err := s.handleClient(session, msg); err != nil {
			if !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
				log.Printf("[server] client error: %v", err)
			}
			session.conn.Close()
		}
		s.removeClient(session)
		return
	}

	if msg.Type == "proxy" {
		// Proxy data connection from Client
		s.dispatchProxyConnection(conn, msg.ID)
		return
	}

	log.Printf("[server] unknown handshake type: %s", msg.Type)
	conn.Close()
}

func (s *server) rejectClient(session *clientSession, reason string) error {
	_ = session.enc.Encode(tunnel.Message{Type: "error", Error: reason})
	return fmt.Errorf("registration rejected for %s: %s", session.remoteIP, reason)
}

func (s *server) handleClient(session *clientSession, msg tunnel.Message) error {
	if msg.Type != "register" {
		return fmt.Errorf("expected register message, got: %s", msg.Type)
	}
	if s.shutdown.Load() {
		return s.rejectClient(session, "server is restarting, please retry")
	}
	if until, reason, blocked := s.isBlocked(session.remoteIP); blocked {
		return s.rejectClient(session, fmt.Sprintf("your IP is blocked until %s: %s", until.Format(time.RFC3339), reason))
	}
	if !s.checkRegistrationRateLimit(session.remoteIP) {
		return s.rejectClient(session, "rate limit exceeded, please slow down")
	}

	_ = session.state.TransitionTo(tunnel.StateConnecting)
	_ = session.state.TransitionTo(tunnel.StateTLSHandshake)
	_ = session.state.TransitionTo(tunnel.StateAuthenticating)

	session.clientVersion = strings.TrimSpace(msg.Version)

	// Optional account authentication (proxvn login <api-key>).
	if tok := strings.TrimSpace(msg.Token); tok != "" {
		if s.db == nil {
			return s.rejectClient(session, "accounts are not enabled on this server")
		}
		u, err := s.db.GetUserByAPIKey(tok)
		if err != nil {
			return s.rejectClient(session, "invalid API key — run: proxvn login <api-key>")
		}
		session.userID = database.NormID(u.ID.String())
		session.username = u.Username
	}
	clientID := sanitizeClientID(msg.ClientID)
	reqKey := strings.TrimSpace(msg.Key)
	if clientID == "" {
		if len(reqKey) >= 8 {
			clientID = "client-" + reqKey[:8]
		} else {
			clientID = "client"
		}
	}

	// Decide whether this is a reconnect of an existing session (same client
	// ID *and* same key) or a different machine that happens to share the ID
	// (same hostname). Different machines get a unique ID instead of kicking
	// each other off.
	s.clientsMu.Lock()
	oldSession, exists := s.clients[clientID]
	isReconnect := exists && oldSession != nil && reqKey != "" && reqKey == oldSession.key
	if exists && !isReconnect {
		base := clientID
		for i := 0; i < 20; i++ {
			suffix, _ := tunnel.GenerateID()
			candidate := fmt.Sprintf("%s-%s", base, suffix[:4])
			if _, taken := s.clients[candidate]; !taken {
				clientID = candidate
				break
			}
		}
	}
	// Claim the ID atomically (inside the same lock) so concurrent
	// registrations can never end up sharing one map slot.
	session.clientID = clientID
	session.protocol = strings.ToLower(strings.TrimSpace(msg.Protocol))
	switch session.protocol {
	case "tcp", "udp", "http":
	default:
		session.protocol = "tcp"
	}
	s.clients[clientID] = session

	perIP, perUser := 0, 0
	for _, c := range s.clients {
		if c == session {
			continue
		}
		if isReconnect && c == oldSession {
			continue
		}
		if c.remoteIP == session.remoteIP {
			perIP++
		}
		if session.userID != "" && c.userID == session.userID {
			perUser++
		}
	}
	s.clientsMu.Unlock()

	if session.userID != "" {
		if limit := serviceSettings().MaxTunnelsPerUser; limit > 0 && perUser >= limit {
			return s.rejectClient(session, fmt.Sprintf("account limit reached (%d concurrent tunnels)", limit))
		}
	} else if s.maxTunnelsPerIP > 0 && perIP >= s.maxTunnelsPerIP && !isLoopbackIP(session.remoteIP) {
		return s.rejectClient(session, fmt.Sprintf("too many tunnels from your IP (max %d) — log in (proxvn login) for higher limits", s.maxTunnelsPerIP))
	}

	if isReconnect {
		if msg.Generation <= oldSession.generation {
			return s.rejectClient(session, fmt.Sprintf("stale generation %d", msg.Generation))
		}
		log.Printf("[server] client %s reconnecting (generation %d -> %d)", clientID, oldSession.generation, msg.Generation)
		s.unregisterHTTPClient(oldSession)
		_ = oldSession.state.TransitionTo(tunnel.StateClosed)
		oldSession.Close() // closes public listener so the port can be re-bound
	}

	_ = session.state.TransitionTo(tunnel.StateRegistering)

	key := reqKey
	if key == "" {
		var err error
		if key, err = tunnel.GenerateID(); err != nil {
			return fmt.Errorf("failed to generate key: %w", err)
		}
	}

	session.key = key
	session.target = msg.Target
	session.generation = msg.Generation

	// TCP/UDP tunnels get a public port, bound right here so a port that is
	// busy on the host is never handed out.
	if session.protocol == "tcp" || session.protocol == "udp" {
		port, err := s.allocatePublicPort(session, msg.RequestedPort)
		if err != nil {
			log.Printf("[server] port allocation failed for %s: %v", clientID, err)
			return s.rejectClient(session, "no public ports available right now, please retry later")
		}
		session.publicPort = port
	}

	s.addClient(session)

	var baseDomain string
	if session.protocol == "http" {
		if err := s.registerHTTPClient(session, strings.ToLower(strings.TrimSpace(msg.Subdomain))); err != nil {
			log.Printf("[server] Failed to register HTTP client: %v", err)
			return s.rejectClient(session, "HTTP tunneling unavailable: "+err.Error())
		}
		if s.httpProxy != nil {
			baseDomain = s.httpProxy.GetBaseDomain()
		}
	}

	udpSecret, err := tunnel.GenerateKey()
	if err != nil {
		log.Printf("[server] Failed to generate UDP key: %v", err)
	} else {
		session.udpSecret = udpSecret
	}

	resp := tunnel.Message{
		Type:       "registered",
		Key:        key,
		ClientID:   session.clientID,
		RemotePort: session.publicPort,
		Protocol:   session.protocol,
		Version:    tunnel.Version,
		Subdomain:  session.subdomain,
		BaseDomain: baseDomain,
		Account:    session.username,
	}
	if udpSecret != nil {
		resp.UDPSecret = base64.StdEncoding.EncodeToString(udpSecret)
	}
	if err := session.enc.Encode(resp); err != nil {
		return fmt.Errorf("failed to send registration response: %w", err)
	}

	if session.protocol == "http" {
		log.Printf("[server] client %s (%s) registered HTTP https://%s.%s -> %s",
			session.clientID, session.remoteIP, session.subdomain, baseDomain, session.target)
	} else {
		log.Printf("[server] client %s (%s) registered %s %s:%d -> %s",
			session.clientID, session.remoteIP, session.protocol, s.publicHost, session.publicPort, session.target)
	}

	_ = session.state.TransitionTo(tunnel.StateActive)
	go s.heartbeatChecker(session)

	atomic.AddInt64(&s.activeConnections, 1)
	defer atomic.AddInt64(&s.activeConnections, -1)

	switch session.protocol {
	case "tcp":
		go s.startPublicListener(session)
	case "udp":
		go s.startPublicUDPListener(session)
	}

	return s.controlLoop(session)
}

func (s *server) controlLoop(session *clientSession) error {
	for {
		msg := tunnel.Message{}
		if err := session.dec.Decode(&msg); err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}

		session.mu.Lock()
		session.lastSeen = time.Now()
		session.mu.Unlock()

		switch msg.Type {
		case "ping":
			if err := session.enc.Encode(tunnel.Message{Type: "pong"}); err != nil {
				return err
			}
		case "proxy":
			go s.handleProxyRequest(session, msg.ID)
		case "udp_open":
			go s.handleUDPOpen(session, msg)
		case "udp_close":
			s.handleUDPClose(msg.ID)
		case "udp_idle":
			s.handleUDPClose(msg.ID)
		case "proxy_error":
			// Client failed to connect to local target
			s.cancelProxyConnection(msg.ID)
		case "http_response":
			// Handle HTTP response from client
			go s.handleHTTPResponse(msg)
		default:
			log.Printf("[server] unknown message type: %s", msg.Type)
		}
	}
}

func (s *server) startPublicListener(session *clientSession) {
	session.mu.Lock()
	listener := session.publicListener
	session.mu.Unlock()
	if listener == nil {
		log.Printf("[server] no public listener for client %s", session.clientID)
		return
	}
	defer listener.Close()

	for {
		conn, err := listener.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			select {
			case <-session.done:
				return
			default:
			}
			s.logOnce(fmt.Sprintf("[server] public listener error on %d: %v", session.publicPort, err), "pub_accept", 10*time.Second)
			time.Sleep(100 * time.Millisecond)
			continue
		}
		if tc, ok := conn.(*net.TCPConn); ok {
			_ = tc.SetNoDelay(true)
			_ = tc.SetKeepAlivePeriod(30 * time.Second)
		}
		go s.handlePublicConnection(session, conn)
	}
}

// startPublicUDPListener opens a public UDP socket on the tunnel's allocated
// public port and bridges external UDP peers to the client. Each distinct
// external peer (source addr) becomes a udpServerSession: the server tells the
// client to dial its local backend (udp_open), relays peer→client packets via
// the UDP control channel, and writes client→peer replies back out this socket.
func (s *server) startPublicUDPListener(session *clientSession) {
	session.mu.Lock()
	pc := session.publicUDPConn
	session.mu.Unlock()
	if pc == nil {
		log.Printf("[server] no public UDP socket for client %s", session.clientID)
		return
	}
	_ = pc.SetReadBuffer(4 * 1024 * 1024)
	_ = pc.SetWriteBuffer(4 * 1024 * 1024)
	defer pc.Close()

	// extAddr string -> session ID, owned by this goroutine + the GC ticker.
	peers := make(map[string]string)
	var peersMu sync.Mutex

	// Idle GC: drop external peers that have gone quiet so sessions don't leak.
	gcStop := make(chan struct{})
	defer close(gcStop)
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-gcStop:
				return
			case <-session.done:
				return
			case <-ticker.C:
				now := time.Now()
				peersMu.Lock()
				for ext, id := range peers {
					s.udpMu.Lock()
					sess := s.udpSessions[id]
					s.udpMu.Unlock()
					if sess == nil || now.Sub(sess.lastActive) > clientIdleTimeout {
						delete(peers, ext)
						s.sendUDPClose(session.key, id)
						s.handleUDPClose(id)
					}
				}
				peersMu.Unlock()
			}
		}
	}()

	buf := make([]byte, 65535)
	for {
		n, extAddr, err := pc.ReadFromUDP(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) || strings.Contains(err.Error(), "use of closed network connection") {
				return
			}
			log.Printf("[server] public UDP read error on port %d: %v", session.publicPort, err)
			return
		}
		if n == 0 {
			continue
		}

		key := extAddr.String()
		peersMu.Lock()
		sessID, known := peers[key]
		peersMu.Unlock()

		if debugServerUDP {
			log.Printf("[server] inbound UDP %d bytes from peer %s on port %d (known=%v)", n, key, session.publicPort, known)
		}
		if !known {
			if !s.checkUDPSessionRateLimit(session.remoteIP) {
				continue
			}
			id, gerr := tunnel.GenerateID()
			if gerr != nil {
				continue
			}
			sessID = id
			us := &udpServerSession{
				id:         sessID,
				clientKey:  session.key,
				udpSecret:  session.udpSecret,
				inbound:    true,
				publicConn: pc,
				extAddr:    extAddr,
				lastActive: time.Now(),
				closed:     make(chan struct{}),
			}
			s.udpMu.Lock()
			s.udpSessions[sessID] = us
			s.udpMu.Unlock()

			peersMu.Lock()
			peers[key] = sessID
			peersMu.Unlock()

			// Tell the client to open a backend UDP connection for this peer.
			if debugServerUDP {
				log.Printf("[server] inbound UDP new session %s -> sending udp_open to client", sessID)
			}
			if err := session.enc.Encode(tunnel.Message{Type: "udp_open", ID: sessID, Protocol: "udp"}); err != nil {
				s.handleUDPClose(sessID)
				peersMu.Lock()
				delete(peers, key)
				peersMu.Unlock()
				continue
			}
		}

		// Refresh activity so the idle GC keeps live peers alive.
		s.udpMu.Lock()
		if us := s.udpSessions[sessID]; us != nil {
			us.lastActive = time.Now()
		}
		s.udpMu.Unlock()

		payload := make([]byte, n)
		copy(payload, buf[:n])
		if err := s.sendUDPData(session.key, sessID, payload); err != nil && debugServerUDP {
			log.Printf("[server] inbound UDP forward to client failed: %v", err)
		}
	}
}

func (s *server) handlePublicConnection(session *clientSession, publicConn net.Conn) {
	defer publicConn.Close()

	// Generate proxy ID
	proxyID, err := tunnel.GenerateID()
	if err != nil {
		log.Printf("[server] failed to generate proxy ID: %v", err)
		return
	}

	// Register waiter
	waitCh := make(chan net.Conn, 1)
	s.proxyMu.Lock()
	s.proxyWaiting[proxyID] = waitCh
	s.proxyMu.Unlock()

	// Ensure cleanup if ignored
	defer func() {
		s.proxyMu.Lock()
		delete(s.proxyWaiting, proxyID)
		s.proxyMu.Unlock()
	}()

	// Send proxy request to client
	proxyMsg := tunnel.Message{
		Type:     "proxy",
		Key:      session.key,
		ClientID: session.clientID,
		ID:       proxyID,
	}

	if err := session.enc.Encode(proxyMsg); err != nil {
		log.Printf("[server] failed to send proxy request: %v", err)
		return
	}

	// Wait for client to connect back
	select {
	case clientConn := <-waitCh:
		if clientConn == nil {
			s.logOnce(fmt.Sprintf("[server] client refused proxy connection %s", proxyID), "proxy_refused")
			return
		}

		s.handleProxyStream(session, publicConn, clientConn)

	case <-time.After(10 * time.Second):
		s.logOnce(fmt.Sprintf("[server] timeout waiting for client proxy connection %s", proxyID), "proxy_timeout", 15*time.Second)
	}
}

func (s *server) handleProxyStream(session *clientSession, publicConn, clientConn net.Conn) {
	atomic.AddInt64(&session.activeConnections, 1)
	atomic.AddUint64(&session.totalConnections, 1)
	atomic.AddUint64(&s.totalConnections, 1)
	defer atomic.AddInt64(&session.activeConnections, -1)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		proxyCopy(publicConn, clientConn, &session.bytesUp, &s.totalBytesUp)
	}()

	proxyCopy(clientConn, publicConn, &session.bytesDown, &s.totalBytesDown)
	wg.Wait()
}

func proxyCopy(dst, src net.Conn, counter *uint64, totalCounter *uint64) {
	defer dst.Close()
	defer src.Close()

	buf := pool.GlobalBufferPool.Get(32 * 1024)
	defer pool.GlobalBufferPool.Put(buf)

	for {
		nr, er := src.Read(buf)
		if nr > 0 {
			atomic.AddUint64(counter, uint64(nr))
			if totalCounter != nil {
				atomic.AddUint64(totalCounter, uint64(nr))
			}
			nw, ew := dst.Write(buf[0:nr])
			if nw < 0 || nr < nw {
				nw = 0
				if ew == nil {
					ew = errors.New("invalid write result")
				}
			}
			if ew != nil {
				return
			}
			if nr != nw {
				return // short write
			}
		}
		if er != nil {
			return
		}
	}
}

func (s *server) dispatchProxyConnection(conn net.Conn, proxyID string) {
	s.proxyMu.Lock()
	ch, ok := s.proxyWaiting[proxyID]
	if ok {
		delete(s.proxyWaiting, proxyID)
	}
	s.proxyMu.Unlock()

	if !ok {
		log.Printf("[server] unexpected proxy connection for ID %s", proxyID)
		conn.Close()
		return
	}

	// Send to waiting public handler
	select {
	case ch <- conn:
	case <-time.After(10 * time.Second):
		log.Printf("[server] timeout waiting for public handler to accept proxy connection %s", proxyID)
		conn.Close()
	}
}

func (s *server) cancelProxyConnection(proxyID string) {
	s.proxyMu.Lock()
	ch, ok := s.proxyWaiting[proxyID]
	if ok {
		delete(s.proxyWaiting, proxyID)
	}
	s.proxyMu.Unlock()

	if ok {
		// Signal cancellation by sending nil
		select {
		case ch <- nil:
		default:
		}
	}
}

func (s *server) handleProxyRequest(session *clientSession, proxyID string) {
	// This is just a notification log if needed, logic is in handlePublicConnection
}

func (s *server) handleUDPOpen(session *clientSession, msg tunnel.Message) {
	if session.protocol != "udp" {
		return
	}

	// Check rate limit for UDP session creation
	if !s.checkUDPSessionRateLimit(session.remoteIP) {
		log.Printf("[server] rate limit exceeded for UDP session creation from %s", session.remoteIP)
		return
	}

	// Parse remote address
	remoteAddr := strings.TrimSpace(msg.RemoteAddr)
	if remoteAddr == "" {
		log.Printf("[server] UDP open missing remote address")
		return
	}

	addr, err := net.ResolveUDPAddr("udp", remoteAddr)
	if err != nil {
		log.Printf("[server] invalid UDP remote address %s: %v", remoteAddr, err)
		return
	}

	// Validate address to prevent SSRF (Simple check for private ranges)
	// In production, use a more robust library to check against all private/multicast ranges.
	udpIP := addr.IP
	if udpIP.IsLoopback() || udpIP.IsPrivate() || udpIP.IsMulticast() {
		log.Printf("[server] blocked UDP attempt to restricted address %s", remoteAddr)
		return
	}

	// Create UDP connection
	conn, err := net.DialUDP("udp", nil, addr)
	if err != nil {
		log.Printf("[server] failed to create UDP connection to %s: %v", remoteAddr, err)
		return
	}

	udpSession := &udpServerSession{
		id:         msg.ID,
		clientKey:  session.key,
		udpSecret:  session.udpSecret,
		conn:       conn,
		remoteAddr: addr,
		closed:     make(chan struct{}),
	}

	s.udpMu.Lock()
	s.udpSessions[msg.ID] = udpSession
	s.udpMu.Unlock()

	go s.readFromUDPRemote(udpSession)
	log.Printf("[server] UDP session %s opened for %s", msg.ID, remoteAddr)
}

func (s *server) handleUDPClose(sessionID string) {
	s.udpMu.Lock()
	session := s.udpSessions[sessionID]
	if session != nil {
		delete(s.udpSessions, sessionID)
	}
	s.udpMu.Unlock()

	if session != nil {
		session.Close()
		log.Printf("[server] UDP session %s closed", sessionID)
	}
}

func (s *server) readFromUDPRemote(session *udpServerSession) {
	defer s.handleUDPClose(session.id)

	buf := make([]byte, 65535)
	for {
		// Outbound UDP sessions are closed after 2 minutes without replies so
		// abandoned flows never leak sockets/goroutines.
		_ = session.conn.SetReadDeadline(time.Now().Add(2 * time.Minute))
		n, err := session.conn.Read(buf)
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				return
			}
			if !errors.Is(err, net.ErrClosed) {
				log.Printf("[server] UDP read error for session %s: %v", session.id, err)
			}
			return
		}

		if n == 0 {
			continue
		}

		payload := make([]byte, n)
		copy(payload, buf[:n])

		// Send to client via UDP control
		if err := s.sendUDPData(session.clientKey, session.id, payload); err != nil {
			log.Printf("[server] failed to send UDP data to client: %v", err)
			return
		}
	}
}

func (s *server) readUDPControl() {
	if s.udpServer == nil {
		return
	}

	buf := make([]byte, 65535)
	for {
		n, addr, err := s.udpServer.ReadFromUDP(buf)
		if err != nil {
			if !errors.Is(err, net.ErrClosed) {
				log.Printf("[server] UDP control read error: %v", err)
			}
			return
		}

		if n == 0 {
			continue
		}

		packet := make([]byte, n)
		copy(packet, buf[:n])
		s.handleUDPControlPacket(packet, addr)
	}
}

func (s *server) handleUDPControlPacket(packet []byte, addr *net.UDPAddr) {
	if len(packet) < 3 {
		return
	}

	msgType := packet[0]
	key, idx, ok := decodeUDPField(packet, 1)
	if !ok || key == "" {
		return
	}

	// Remember this client's UDP control address so inbound (public→client)
	// sessions can reach it even before the client has sent session data.
	s.udpMu.Lock()
	s.udpClientAddrs[key] = addr
	s.udpMu.Unlock()

	switch msgType {
	case udpMsgHandshake:
		_ = s.sendUDPResponse(addr, udpMsgHandshake, key, "", nil)
	case udpMsgData:
		id, next, ok := decodeUDPField(packet, idx)
		if !ok || id == "" {
			return
		}

		payload := make([]byte, len(packet)-next)
		copy(payload, packet[next:])

		s.handleUDPDataFromClient(key, id, payload, addr)
	case udpMsgClose:
		id, _, ok := decodeUDPField(packet, idx)
		if !ok || id == "" {
			return
		}
		s.handleUDPClose(id)
	case udpMsgPing:
		payload := make([]byte, len(packet)-idx)
		copy(payload, packet[idx:])
		_ = s.sendUDPResponse(addr, udpMsgPong, key, "", payload)
	}
}

func (s *server) handleUDPDataFromClient(clientKey, sessionID string, payload []byte, clientAddr *net.UDPAddr) {
	s.udpMu.Lock()
	session := s.udpSessions[sessionID]
	s.udpMu.Unlock()

	if session == nil || session.clientKey != clientKey {
		log.Printf("[server] UDP data for unknown or mismatched session %s", sessionID)
		return
	}

	// Update client address for return traffic
	if session.clientAddr == nil || session.clientAddr.String() != clientAddr.String() {
		session.clientAddr = clientAddr
	}
	session.lastActive = time.Now()

	// Decrypt if secret is available
	if session.udpSecret != nil {
		decrypted, err := tunnel.DecryptUDP(session.udpSecret, payload)
		if err != nil {
			log.Printf("[server] UDP decryption failed for session %s: %v", sessionID, err)
			return
		}
		payload = decrypted
	}

	// Inbound session: reply goes back out the public socket to the external peer.
	if session.inbound {
		if session.publicConn == nil || session.extAddr == nil {
			return
		}
		if _, err := session.publicConn.WriteToUDP(payload, session.extAddr); err != nil {
			if debugServerUDP {
				log.Printf("[server] failed to write UDP to peer for session %s: %v", sessionID, err)
			}
			s.handleUDPClose(sessionID)
		}
		return
	}

	// Outbound session: forward to the dialed remote.
	if session.conn == nil {
		return
	}
	if _, err := session.conn.Write(payload); err != nil {
		log.Printf("[server] failed to write UDP to remote for session %s: %v", sessionID, err)
		s.handleUDPClose(sessionID)
	}
}

func (s *server) sendUDPData(clientKey, sessionID string, payload []byte) error {
	s.udpMu.Lock()
	session := s.udpSessions[sessionID]
	s.udpMu.Unlock()

	if session == nil {
		return errors.New("udp session not found")
	}

	// Encrypt if secret is available
	if session.udpSecret != nil {
		encrypted, err := tunnel.EncryptUDP(session.udpSecret, payload)
		if err != nil {
			return fmt.Errorf("encryption failed: %w", err)
		}
		payload = encrypted
	}

	// Resolve where to send: the session's learned client addr, or the last
	// known UDP control addr for this client (needed for inbound sessions
	// before the client has replied on this particular session).
	dst := session.clientAddr
	if dst == nil {
		s.udpMu.Lock()
		dst = s.udpClientAddrs[clientKey]
		s.udpMu.Unlock()
	}
	if debugServerUDP {
		log.Printf("[server] sendUDPData session=%s clientKey=%q dst=%v sessionAddr=%v", sessionID, clientKey, dst, session.clientAddr)
	}
	if dst == nil {
		// Don't know where the client is yet; drop.
		return nil
	}

	return s.writeUDP(udpMsgData, clientKey, sessionID, payload, dst)
}

// sendUDPClose notifies the client that a UDP session is finished so it can
// tear down the matching backend connection.
func (s *server) sendUDPClose(clientKey, sessionID string) {
	s.udpMu.Lock()
	dst := s.udpClientAddrs[clientKey]
	s.udpMu.Unlock()
	if dst == nil {
		return
	}
	_ = s.writeUDP(udpMsgClose, clientKey, sessionID, nil, dst)
}

func (s *server) sendUDPResponse(addr *net.UDPAddr, msgType byte, key, id string, payload []byte) error {
	// Pings/Handshakes are not encrypted (for now, or use separate secret?)
	// Handshake doesn't have secret yet.
	// Ping payload is random bytes, less critical.
	// Ideally encrypt pings too if key established.
	return s.writeUDP(msgType, key, id, payload, addr)
}

func (s *server) writeUDP(msgType byte, key, id string, payload []byte, addr *net.UDPAddr) error {
	if s.udpServer == nil {
		return errors.New("UDP server not available")
	}

	buf := buildUDPMessage(msgType, key, id, payload)
	_, err := s.udpServer.WriteToUDP(buf, addr)
	return err
}

func (s *server) heartbeatChecker(session *clientSession) {
	ticker := time.NewTicker(heartbeatInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			session.mu.Lock()
			idle := time.Since(session.lastSeen)
			session.mu.Unlock()

			if idle > clientIdleTimeout {
				log.Printf("[server] client %s idle timeout, disconnecting", session.clientID)
				session.Close()
				return
			}
		case <-session.done:
			return
		}
	}
}

func (s *server) addClient(session *clientSession) {
	s.clientsMu.Lock()
	s.clients[session.clientID] = session
	s.clientsMu.Unlock()
}

func (s *server) removeClient(session *clientSession) {
	_ = session.state.TransitionTo(tunnel.StateClosed)
	s.clientsMu.Lock()
	existingSession, exists := s.clients[session.clientID]
	if exists && existingSession == session {
		delete(s.clients, session.clientID)

		// Keep the port / subdomain for this client key for a short window so
		// a reconnecting client gets the same address back.
		if session.publicPort > 0 && session.key != "" {
			_ = s.reservations.ReservePort(session.key, session.publicPort, ttlFor(session))
		}
		if session.protocol == "http" && session.subdomain != "" && session.key != "" {
			_ = s.reservations.ReserveSubdomain(session.key, session.subdomain, ttlFor(session))
		}
		log.Printf("[server] client %s disconnected (up %s, down %s, %s online)", session.clientID,
			humanBytes(atomic.LoadUint64(&session.bytesUp)), humanBytes(atomic.LoadUint64(&session.bytesDown)),
			time.Since(session.connectedAt).Round(time.Second))
	}
	s.clientsMu.Unlock()

	// Always ensure this specific session is closed
	// Unregister from HTTP proxy if applicable
	if existingSession == session {
		s.unregisterHTTPClient(session)
	}
	session.Close()
}

func (s *server) logOnce(message, key string, cooldown ...time.Duration) {
	if message == "" || key == "" {
		return
	}

	interval := 30 * time.Second
	if len(cooldown) > 0 {
		interval = cooldown[0]
	}

	now := time.Now()
	s.throttleMu.Lock()
	last, ok := s.throttledLogs[key]
	if ok && now.Sub(last) < interval {
		s.throttleMu.Unlock()
		return
	}
	s.throttledLogs[key] = now
	s.throttleMu.Unlock()

	log.Println(message)
}

func (s *server) getClient(clientID string) *clientSession {
	s.clientsMu.RLock()
	defer s.clientsMu.RUnlock()
	return s.clients[clientID]
}

func (session *clientSession) Close() {
	session.closeOnce.Do(func() {
		close(session.done)
		if session.conn != nil {
			session.conn.Close()
		}

		session.mu.Lock()
		if session.publicListener != nil {
			session.publicListener.Close()
		}
		if session.publicUDPConn != nil {
			session.publicUDPConn.Close()
		}
		session.mu.Unlock()

		// Forget this client's UDP control address.
		if session.server != nil && session.key != "" {
			session.server.udpMu.Lock()
			delete(session.server.udpClientAddrs, session.key)
			session.server.udpMu.Unlock()
		}
	})
}

func (s *udpServerSession) Close() {
	s.closeOnce.Do(func() {
		close(s.closed)
		if s.timer != nil {
			s.timer.Stop()
		}
		if s.conn != nil {
			s.conn.Close()
		}
	})
}

func decodeUDPField(packet []byte, offset int) (string, int, bool) {
	if offset+2 > len(packet) {
		return "", offset, false
	}
	l := int(binary.BigEndian.Uint16(packet[offset : offset+2]))
	offset += 2
	if l < 0 || offset+l > len(packet) {
		return "", offset, false
	}
	return string(packet[offset : offset+l]), offset + l, true
}

// resolvePublicHost returns the public host/IP advertised to clients for
// TCP/UDP tunnels. It prefers the configured value (PUBLIC_HOST), then falls
// back to auto-detecting the outbound IP, and finally to 127.0.0.1.
func resolvePublicHost(configured string) string {
	if configured != "" {
		return configured
	}
	if ip := detectOutboundIP(); ip != "" {
		log.Printf("[server] PUBLIC_HOST not set, auto-detected public host: %s", ip)
		return ip
	}
	log.Printf("[server] PUBLIC_HOST not set and auto-detection failed, falling back to 127.0.0.1")
	return "127.0.0.1"
}

// detectOutboundIP determines the local address used for outbound traffic
// without sending any packets (UDP "connect" only sets the route).
func detectOutboundIP() string {
	conn, err := net.Dial("udp", "8.8.8.8:80")
	if err != nil {
		return ""
	}
	defer conn.Close()
	if addr, ok := conn.LocalAddr().(*net.UDPAddr); ok {
		return addr.IP.String()
	}
	return ""
}

func buildUDPMessage(msgType byte, key, id string, payload []byte) []byte {
	keyLen := len(key)
	idLen := len(id)
	total := 1 + 2 + keyLen
	if msgType != udpMsgHandshake {
		total += 2 + idLen
	}
	total += len(payload)
	buf := make([]byte, total)
	buf[0] = msgType
	// #nosec G115
	binary.BigEndian.PutUint16(buf[1:], uint16(keyLen))
	copy(buf[3:], key)
	offset := 3 + keyLen
	if msgType != udpMsgHandshake {
		// #nosec G115
		binary.BigEndian.PutUint16(buf[offset:], uint16(idLen))
		offset += 2
		copy(buf[offset:], id)
		offset += idLen
	}
	copy(buf[offset:], payload)
	return buf
}

func (s *server) Shutdown(db *database.Database) {
	if !s.shutdown.CompareAndSwap(false, true) {
		return
	}
	log.Println("[server] graceful shutdown started")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if s.httpProxy != nil {
		s.httpProxy.Shutdown(ctx)
	}

	// 1. Close main tunnel listener to stop accepting new tunnels
	if s.listener != nil {
		log.Println("[server] closing tunnel listener")
		s.listener.Close()
	}
	if s.udpServer != nil {
		log.Println("[server] closing UDP listener")
		s.udpServer.Close()
	}
	if s.httpServer != nil {
		log.Println("[server] closing dashboard listener")
		_ = s.httpServer.Shutdown(ctx)
	}

	// 2. Disconnect and persist active clients
	s.clientsMu.Lock()
	log.Printf("[server] disconnecting %d clients (addresses reserved for reconnect)", len(s.clients))
	for _, client := range s.clients {
		if client.publicPort > 0 && client.key != "" {
			_ = s.reservations.ReservePort(client.key, client.publicPort, ttlFor(client))
		}
		if client.protocol == "http" && client.subdomain != "" && client.key != "" {
			_ = s.reservations.ReserveSubdomain(client.key, client.subdomain, ttlFor(client))
		}
		client.Close()
	}
	s.clientsMu.Unlock()

	// 3. Flush database WAL cache
	if db != nil {
		log.Println("[database] WAL checkpoint")
		if _, err := db.GetDB().Exec("PRAGMA wal_checkpoint(TRUNCATE);"); err != nil {
			log.Printf("[database] WAL checkpoint error: %v", err)
		}
		_ = db.Close()
	}

	log.Println("[server] shutdown complete")
	os.Exit(0)
}

type MaskedWriter struct {
	underlying io.Writer
}

func NewMaskedWriter(underlying io.Writer) *MaskedWriter {
	return &MaskedWriter{underlying: underlying}
}

func (mw *MaskedWriter) Write(p []byte) (n int, err error) {
	str := string(p)
	str = regexp.MustCompile(`(?i)bearer\s+[A-Za-z0-9-_=\.]+`).ReplaceAllString(str, "Bearer [REDACTED]")
	str = regexp.MustCompile(`(?i)token[=:\s"]+[A-Za-z0-9-_=\.]+`).ReplaceAllString(str, "token=[REDACTED]")
	str = regexp.MustCompile(`(?i)password[=:\s"]+[a-zA-Z0-9-_]+`).ReplaceAllString(str, "password=[REDACTED]")
	str = regexp.MustCompile(`(?i)cookie[=:\s"]+[a-zA-Z0-9-_]+`).ReplaceAllString(str, "cookie=[REDACTED]")
	str = regexp.MustCompile(`(?i)api_key[=:\s"]+[a-zA-Z0-9-_]+`).ReplaceAllString(str, "api_key=[REDACTED]")

	_, err = mw.underlying.Write([]byte(str))
	return len(p), err
}
