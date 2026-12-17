package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/subtle"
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
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"

	"proxvn/backend/internal/config"
	"proxvn/backend/internal/database"
	httpproxy "proxvn/backend/internal/http"
	"proxvn/backend/internal/models"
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
	maxConnections      = 10000
	bufferSize          = 32768 // 32KB buffers
	maxThrottledLogKeys = 4096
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
	promoting      sync.Map // port -> a promoteStandby retry is due
	listenPort     int
	publicHost     string // Public host/IP advertised to clients for TCP/UDP tunnels
	clients        map[string]*clientSession
	clientsMu      sync.RWMutex
	registrationMu sync.Mutex // serialize registration, validation, and publication

	// Public port pool for TCP/UDP tunnels (random, skips host-busy ports)
	ports *portPool
	cfg   *config.Config

	// Reservation store for reconnecting clients (SQLite or Memory)
	reservations ReservationStore
	listener     net.Listener
	lifecycleMu  sync.Mutex // listener publication must not race graceful shutdown

	udpServer   *net.UDPConn
	udpMu       sync.Mutex
	udpSessions map[string]*udpServerSession
	// Last known UDP control address of each client, keyed by client key.
	// Needed so the server can push inbound (public→client) UDP packets even
	// before the client has sent any data for a given session.
	udpClientAddrs map[string]*net.UDPAddr
	udpClients     map[string]*clientSession // authenticated UDP routing tokens
	httpServer     *http.Server
	proxyWaiting   map[string]chan net.Conn
	proxyOwners    map[string]*clientSession
	proxyMu        sync.Mutex
	httpProxy      *httpproxy.HTTPProxyServer
	httpRequests   map[string]chan *httpproxy.HTTPResponse
	httpReqMu      sync.Mutex

	// Rate limiting
	rateLimiters   map[string]*rateLimiter
	rateLimitersMu sync.Mutex
	rateLimitSweep time.Time
	handshakeRate  *rate.Limiter
	handshakes     int
	publicStreams  int
	udpAuthPackets *rate.Limiter // guarded by udpMu; independent of authenticated owner quotas
	udpAuthBytes   *rate.Limiter // fixed global state: untrusted sources cannot allocate limiter entries

	// Connection limiting
	connSemaphore chan struct{}

	runtimeStart      time.Time
	totalConnections  uint64
	activeConnections int64
	totalBytesUp      uint64
	totalBytesDown    uint64

	throttleMu    sync.Mutex
	throttledLogs map[string]time.Time
	throttleSweep time.Time

	// Abuse control
	maxTunnelsPerIP int
	blockMu         sync.Mutex
	blocked         map[string]blockEntry // ip -> block info

	// Visitor rate limiting for HTTP tunnels
	visitorMu       sync.Mutex
	visitorLimiters map[string]*visitorLimiter

	sysStats           *systemSampler
	static             *staticSite
	mail               *accountMail
	connectionSettings *connectionSettingsStore
	l4                 *l4Shield  // L4 shield settings and helper link (shield.go)
	link               *linkState // optional NovaWAF link (link.go)
	db                 *database.Database
	shutdown           atomic.Bool
	updateReadiness    *serverUpdateReadiness
	sshGateway         *sshGateway
}

type blockEntry struct {
	Until  time.Time `json:"until"`
	Reason string    `json:"reason"`
}

type rateLimiter struct {
	registrations *rate.Limiter
	httpRequests  *rate.Limiter
	udpSessions   *rate.Limiter
	connections   *rate.Limiter
	publicTCP     *rate.Limiter
	sshAuthFails  *rate.Limiter // failed SSH gateway API keys (lazy)
	handshakes    int
	publicStreams int
	lastSeen      time.Time
}

type clientSession struct {
	server          *server // Reference to parent server for HTTP response handling
	conn            net.Conn
	enc             *jsonWriter
	dec             *jsonReader
	clientID        string
	key             string
	target          string
	protocol        string
	publicPort      int
	subdomain       string // For HTTP tunneling
	generation      int64  // Client generation ID to prevent ghost sessions
	state           *tunnel.StateMachine
	lastSeen        time.Time
	closeOnce       sync.Once
	done            chan struct{}
	mu              sync.Mutex
	bytesUp         uint64
	bytesDown       uint64
	remoteIP        string
	connectedAt     time.Time
	clientVersion   string
	userID          string // set when the client authenticated with an API key
	username        string
	udpSecret       []byte // Key for UDP encryption
	udpKey          string // Public UDP routing token; never expose the reconnect key
	udpReplay       tunnel.UDPReplayWindow
	publicListener  net.Listener
	publicUDPConn   *net.UDPConn            // Public UDP listener for inbound (proto=udp) tunnels
	streams         map[*ownedConn]struct{} // active data streams owned by this control session
	udpSessionCount int                     // guarded by server.udpMu
	udpSessionRate  *rate.Limiter           // guarded by server.udpMu
	udpPacketRate   *rate.Limiter           // guarded by server.udpMu
	udpByteRate     *rate.Limiter           // guarded by server.udpMu

	activeConnections int64
	totalConnections  uint64

	// SSH gateway sessions (via == "ssh") have no JSON control channel: data
	// streams are SSH "forwarded-tcpip" channels opened by openStream, and
	// operator messages go to the user's terminal through notify.
	via        string
	ephemeral  bool      // never reserve the address after disconnect
	warn       bool      // anonymous HTTP: visitors see the abuse interstitial
	expiresAt  time.Time // zero = no hard lifetime
	openStream func(ctx context.Context, originAddr string, originPort uint32) (net.Conn, error)
	notify     func(msg string)
	// SSH gateway extras: owner-chosen options (auth, allowlist, headers),
	// the live request log, and raw TLS passthrough (tls@).
	options     func(ctx context.Context) (*httpproxy.TunnelOptions, error)
	observe     func(httpproxy.RequestLog)
	passthrough bool
	edgeOnly    bool // NovaWAF origin: only signed edge requests reach it (link.go)
	linkPort    int  // NovaWAF L4 app: its fixed public port (link.go)
	// several machines behind one NovaWAF service (standby.go)
	pool      string // sessions with the same pool share their address
	standby   atomic.Bool
	listening atomic.Bool // its accept or read loop runs
	suspect   httpproxy.Suspicion
}

// AbuseWarning implements httpproxy.AbuseWarner.
func (session *clientSession) AbuseWarning() bool { return session.warn }

type udpServerSession struct {
	id         string
	owner      *clientSession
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
	dec   *json.Decoder
	mu    sync.Mutex
	limit *tunnel.ControlReader
}

type bufferedConn struct {
	net.Conn
	reader        *bufio.Reader
	skipDelimiter bool
}

type ownedConn struct {
	net.Conn
	owner    *clientSession
	once     sync.Once
	closeErr error
}

// admissionConn holds a public socket's admission slot until the socket closes,
// including time spent waiting for a client to establish its proxy stream.
type admissionConn struct {
	net.Conn
	once    sync.Once
	release func()
	err     error
}

func (c *admissionConn) Close() error {
	c.once.Do(func() {
		c.err = c.Conn.Close()
		c.release()
	})
	return c.err
}

func (c *ownedConn) Close() error {
	c.once.Do(func() {
		c.closeErr = c.Conn.Close()
		c.owner.mu.Lock()
		delete(c.owner.streams, c)
		c.owner.mu.Unlock()
	})
	return c.closeErr
}

func (session *clientSession) ownStream(conn net.Conn) net.Conn {
	session.mu.Lock()
	defer session.mu.Unlock()
	select {
	case <-session.done:
		return nil
	default:
	}
	if len(session.streams) >= 256 {
		return nil
	}
	if session.streams == nil {
		session.streams = make(map[*ownedConn]struct{})
	}
	owned := &ownedConn{Conn: conn, owner: session}
	session.streams[owned] = struct{}{}
	return owned
}

func (c *bufferedConn) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if c.skipDelimiter {
		c.skipDelimiter = false
		if delimiter, err := c.reader.Peek(1); err == nil && delimiter[0] == '\n' {
			_, _ = c.reader.ReadByte()
		}
	}
	return c.reader.Read(p)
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
	if r.limit != nil {
		r.limit.Reset()
	}
	return r.dec.Decode(msg)
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "version", "--version":
			fmt.Fprintln(os.Stdout, tunnel.Version)
			return
		case "update":
			if err := runServerUpdate(os.Args[2:], os.Stdout); err != nil {
				fmt.Fprintln(os.Stderr, "[update]", err)
				os.Exit(1)
			}
			return
		}
	}
	// Custom usage message with setup guide
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, `ProxVN Server %s — tunnel server cho HTTP, TCP, UDP và chia sẻ file

Cách dùng:
  proxvn-server [-port 8881]
  proxvn-server version
  proxvn-server update --check|--status|--stage|--apply|--rollback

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
		log.Fatalf("[server] invalid configuration: %v", err)
	}
	if cfg.Server.DataDir == "" {
		cfg.Server.DataDir = "."
	}
	if err := os.MkdirAll(cfg.Server.DataDir, 0o750); err != nil {
		log.Fatalf("[server] cannot prepare data directory: %v", err)
	}
	// Every binary replacement/database restore takes this same OS lock. It
	// cannot race a running server or break any of its active tunnel sessions.
	runtimeLock, err := acquireServerUpdateLock(cfg.Server.DataDir)
	if err != nil {
		log.Fatalf("[server] data directory is already in use or inaccessible: %v", err)
	}
	defer runtimeLock.Close()

	tuneRuntime()

	// JWT secret: never run with the well-known default.
	cfg.Auth.JWTSecret = ensureJWTSecret(cfg.Auth.JWTSecret, cfg.Server.DataDir)

	var db *database.Database
	if dbDSN := cfg.GetDatabaseDSN(); dbDSN != "" {
		db, err = database.NewDatabase(dbDSN)
		if err != nil {
			log.Fatalf("[database] failed to initialize configured database: %v", err)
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
		updateReadiness: newServerUpdateReadiness(cfg),
	}
	srv.runtimeStart = time.Now()
	srv.throttledLogs = make(map[string]time.Time)
	srv.ports = srv.buildPortPool()
	srv.sysStats = newSystemSampler(15 * time.Second)

	go srv.cleanupRateLimiters()
	go srv.persistReservations(2 * time.Minute)
	startReservationCleanupTicker(resStore, srv)

	// Site + API router (served on the dashboard port and in-process by the HTTPS proxy)
	srv.prepareSSHGateway()
	site := srv.buildRouter(cfg, db)
	go srv.startDashboardListener(site)
	srv.initHTTPProxy(cfg, site)
	srv.startSSHGateway()
	stopUpdates := startServerAutoUpdater(cfg, *portFlag)
	defer stopUpdates()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(stop)
	shutdownDone := make(chan struct{})
	go func() {
		<-stop
		srv.Shutdown(db)
		close(shutdownDone)
	}()

	if err := srv.run(); err != nil {
		srv.Shutdown(db)
		log.Fatalf("[server] fatal error: %v", err)
	}
	// Closing the tunnel listener wakes run before persistence and HTTP drain
	// finish. Keep main alive until the signal handler completes every step.
	if srv.shutdown.Load() {
		<-shutdownDone
	}
}

func (s *server) run() error {
	if s.shutdown.Load() {
		return nil
	}
	tunnelPort := s.listenPort + 1 // 8882 for tunnel control
	if err := s.startUDPServer(tunnelPort); err != nil {
		log.Printf("[tunnel] Failed to start UDP server: %v", err)
	} else if s.updateReadiness != nil {
		s.updateReadiness.udp.Store(true)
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
	s.lifecycleMu.Lock()
	if s.shutdown.Load() {
		s.lifecycleMu.Unlock()
		_ = listener.Close()
		return nil
	}
	s.listener = listener
	s.lifecycleMu.Unlock()
	if s.updateReadiness != nil {
		s.updateReadiness.tunnel.Store(true)
	}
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
		host, _, _ := net.SplitHostPort(conn.RemoteAddr().String())
		finishHandshake, allowed := s.admitControlConnection(host)
		if !allowed {
			_ = conn.Close()
			continue
		}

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
				s.handleAdmittedConnection(conn, finishHandshake)
			}()
		default:
			finishHandshake()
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

	s.lifecycleMu.Lock()
	if s.shutdown.Load() {
		s.lifecycleMu.Unlock()
		_ = conn.Close()
		return net.ErrClosed
	}
	s.udpServer = conn
	s.lifecycleMu.Unlock()
	_ = conn.SetReadBuffer(4 * 1024 * 1024)
	_ = conn.SetWriteBuffer(4 * 1024 * 1024)

	go s.readUDPControl()
	log.Printf("[tunnel] UDP server listening on port %d", port)
	return nil
}

func (s *server) handleConnection(conn net.Conn) {
	host, _, _ := net.SplitHostPort(conn.RemoteAddr().String())
	finishHandshake, allowed := s.admitControlConnection(host)
	if !allowed {
		_ = conn.Close()
		return
	}
	s.handleAdmittedConnection(conn, finishHandshake)
}

func (s *server) handleAdmittedConnection(conn net.Conn, finishHandshake func()) {
	defer finishHandshake()
	// Don't close immediately here, responsibility passed to handlers

	// The TLS handshake and the first message must arrive quickly; this stops
	// idle/slowloris connections from pinning connection slots.
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))

	br := bufio.NewReader(conn)
	if _, err := br.Peek(1); err != nil {
		if !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
			_ = err
		}
		conn.Close()
		return
	}

	limited := tunnel.NewControlReader(br, tunnel.MaxControlMessageBytes)
	dec := tunnel.NewDecoder(limited)

	var msg tunnel.Message
	if err := dec.Decode(&msg); err != nil {
		if !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
			s.logOnce(fmt.Sprintf("[server] failed to decode handshake: %v", err), "handshake_decode", 10*time.Second)
		}
		conn.Close()
		return
	}
	_ = conn.SetDeadline(time.Time{})
	finishHandshake()

	if msg.Type == "register" {
		// New client session
		session := &clientSession{
			server:      s, // Set parent server reference for HTTP response handling
			conn:        conn,
			enc:         &jsonWriter{enc: tunnel.NewEncoder(conn), conn: conn},
			dec:         &jsonReader{dec: dec, limit: limited}, // Preserve decoder buffering and reset per-message budget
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
				s.logOnce(fmt.Sprintf("[server] client error: %v", err), "client_error", 10*time.Second)
			}
			session.conn.Close()
		}
		s.removeClient(session)
		return
	}

	if msg.Type == "proxy" {
		// Proxy data connection from Client
		// JSON and bufio may already hold the first bytes of the raw stream.
		// Hand those bytes to the proxy instead of silently dropping them.
		raw := &bufferedConn{Conn: conn, reader: bufio.NewReader(io.MultiReader(dec.Buffered(), br)), skipDelimiter: true}
		s.dispatchProxyConnection(raw, msg.ID, msg.Key)
		return
	}

	s.logOnce(fmt.Sprintf("[server] unknown handshake type: %.128q", msg.Type), "handshake_type", 10*time.Second)
	conn.Close()
}

func (s *server) rejectClient(session *clientSession, reason string) error {
	events().add(serverEvent{Kind: "tunnel_refused", IP: session.remoteIP, User: session.username, Message: reason})
	_ = session.enc.Encode(tunnel.Message{Type: "error", Error: reason, Version: tunnel.Version})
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

	baseDomain, err := s.prepareClient(session, msg)
	if err != nil {
		return s.rejectClient(session, err.Error())
	}

	resp := tunnel.Message{
		Type: "registered", Key: session.key, ClientID: session.clientID,
		RemotePort: session.publicPort, Protocol: session.protocol, Version: tunnel.Version,
		Subdomain: session.subdomain, BaseDomain: baseDomain, Account: session.username,
		PublicHost: s.advertisedPublicHost(),
		UDPSecret:  base64.StdEncoding.EncodeToString(session.udpSecret),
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

// prepareClient validates a registration before replacing any live session.
// Registration fields become immutable before the session enters clients.
func (s *server) prepareClient(session *clientSession, msg tunnel.Message) (string, error) {
	if err := tunnel.ValidatePeerVersion(msg.Version); err != nil {
		return "", err
	}
	session.clientVersion = strings.TrimSpace(msg.Version)

	// Optional account authentication (proxvn login <api-key>).
	if tok := strings.TrimSpace(msg.Token); tok != "" {
		if s.db == nil {
			return "", errors.New("accounts are not enabled on this server")
		}
		u, err := s.db.GetUserByAPIKey(tok)
		if err != nil {
			return "", errors.New("invalid API key — run: proxvn login <api-key>")
		}
		if serviceSettings().RequireEmailVerification && !u.EmailVerified && u.Role != models.UserRoleAdmin {
			return "", errors.New("email is not verified — open the verification link before creating a tunnel")
		}
		session.userID = database.NormID(u.ID.String())
		session.username = u.Username
	}
	clientID := sanitizeClientID(msg.ClientID)
	reqKey := strings.TrimSpace(msg.Key)
	if len(reqKey) > 128 || len(msg.Target) > 4096 || len(msg.Version) > 128 {
		return "", errors.New("registration field exceeds size limit")
	}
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
	s.registrationMu.Lock()
	defer s.registrationMu.Unlock()
	s.clientsMu.RLock()
	oldSession, exists := s.clients[clientID]
	isReconnect := exists && oldSession != nil && reqKey != "" && reqKey == oldSession.key
	if !isReconnect && reqKey != "" && session.userID != "" {
		// a process that joined earlier has its own key under another ID
		for id, c := range s.clients {
			if c.pool != "" && c.userID == session.userID && c.key == reqKey && msg.Generation > c.generation {
				clientID, oldSession, exists, isReconnect = id, c, true, true
				break
			}
		}
	}
	// the same process counts its generation up; another one starts at 1
	if isReconnect && msg.Generation <= oldSession.generation && s.joinsPool(session.userID, oldSession) {
		isReconnect, reqKey = false, "" // another process on the same machine
	}
	if isReconnect && msg.Generation <= oldSession.generation {
		s.clientsMu.RUnlock()
		return "", fmt.Errorf("stale generation %d", msg.Generation)
	}
	if isReconnect && oldSession.userID != session.userID {
		s.clientsMu.RUnlock()
		return "", errors.New("reconnect account does not match the existing tunnel")
	}
	if exists && !isReconnect {
		base := clientID
		for i := 0; i < 20; i++ {
			suffix, err := tunnel.GenerateID()
			if err != nil {
				s.clientsMu.RUnlock()
				return "", fmt.Errorf("failed to generate client ID: %w", err)
			}
			candidate := fmt.Sprintf("%s-%s", base, suffix[:4])
			if _, taken := s.clients[candidate]; !taken {
				clientID = candidate
				break
			}
		}
		if _, taken := s.clients[clientID]; taken {
			s.clientsMu.RUnlock()
			return "", errors.New("could not allocate a unique client ID")
		}
	}
	session.clientID = clientID
	session.protocol = strings.ToLower(strings.TrimSpace(msg.Protocol))
	switch session.protocol {
	case "tcp", "udp", "http":
	default:
		session.protocol = "tcp"
	}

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
	s.clientsMu.RUnlock()

	reqSub := strings.ToLower(strings.TrimSpace(msg.Subdomain))
	reqPort := msg.RequestedPort
	if err := s.linkPolicy(session, &reqSub, &reqPort); err != nil {
		return "", err
	}

	if session.userID != "" {
		if limit := serviceSettings().MaxTunnelsPerUser; limit > 0 && perUser >= limit && session.pool == "" {
			return "", fmt.Errorf("account limit reached (%d concurrent tunnels)", limit)
		}
	} else if s.maxTunnelsPerIP > 0 && perIP >= s.maxTunnelsPerIP && !isLoopbackIP(session.remoteIP) {
		return "", fmt.Errorf("too many tunnels from your IP (max %d) — log in (proxvn login) for higher limits", s.maxTunnelsPerIP)
	}

	key := reqKey
	if key == "" {
		var err error
		if key, err = tunnel.GenerateID(); err != nil {
			return "", fmt.Errorf("failed to generate key: %w", err)
		}
	}
	udpSecret, err := tunnel.GenerateKey()
	if err != nil {
		return "", fmt.Errorf("failed to initialize UDP security: %w", err)
	}
	session.key = key
	session.target = msg.Target
	session.generation = msg.Generation
	session.udpSecret = udpSecret
	session.udpKey = tunnel.UDPRoutingKey(udpSecret)

	if isReconnect {
		log.Printf("[server] client %s reconnecting (generation %d -> %d)", clientID, oldSession.generation, msg.Generation)
		s.unregisterHTTPClient(oldSession)
		_ = oldSession.state.TransitionTo(tunnel.StateClosed)
		oldSession.Close() // closes public listener so the port can be re-bound
	}

	_ = session.state.TransitionTo(tunnel.StateRegistering)

	// TCP/UDP tunnels get a public port, bound right here so a port that is
	// busy on the host is never handed out.
	if session.protocol == "tcp" || session.protocol == "udp" {
		port, err := s.allocatePublicPort(session, reqPort)
		if err != nil {
			log.Printf("[server] port allocation failed for %s: %v", clientID, err)
			if session.linkPort > 0 {
				return "", err
			}
			return "", errors.New("no public ports available right now, please retry later")
		}
		session.publicPort = port
	}

	var baseDomain string
	if session.protocol == "http" {
		if err := s.registerHTTPClient(session, reqSub); err != nil {
			log.Printf("[server] Failed to register HTTP client: %v", err)
			return "", fmt.Errorf("HTTP tunneling unavailable: %w", err)
		}
		if s.httpProxy != nil {
			baseDomain = s.httpProxy.GetBaseDomain()
		}
	}

	s.addClient(session)
	return baseDomain, nil
}

func (s *server) controlLoop(session *clientSession) error {
	messages := rate.NewLimiter(1000, 2000)
	for {
		msg := tunnel.Message{}
		if err := session.dec.Decode(&msg); err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		if !messages.Allow() {
			return errors.New("control message rate limit exceeded")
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
			s.handleProxyRequest(session, msg.ID)
		case "udp_open":
			s.handleUDPOpen(session, msg)
		case "udp_close":
			s.closeOwnedUDPSession(session, msg.ID)
		case "udp_idle":
			s.closeOwnedUDPSession(session, msg.ID)
		case "proxy_error":
			// Client failed to connect to local target
			s.cancelProxyConnection(session, msg.ID)
		case "http_response":
			// Handle HTTP response from client
			// Legacy JSON responses have no server-created requests anymore.
		default:
			s.logOnce(fmt.Sprintf("[server] unknown message type: %.128q", msg.Type), "control_type", 10*time.Second)
		}
	}
}

func (s *server) startPublicListener(session *clientSession) {
	if session.standby.Load() || !session.listening.CompareAndSwap(false, true) {
		return // another machine has the port (standby.go)
	}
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
		admitted := s.admitPublicConnection(session, conn)
		if admitted == nil {
			_ = conn.Close()
			continue
		}
		go s.handlePublicConnection(session, admitted)
	}
}

// startPublicUDPListener opens a public UDP socket on the tunnel's allocated
// public port and bridges external UDP peers to the client. Each distinct
// external peer (source addr) becomes a udpServerSession: the server tells the
// client to dial its local backend (udp_open), relays peer→client packets via
// the UDP control channel, and writes client→peer replies back out this socket.
func (s *server) startPublicUDPListener(session *clientSession) {
	if session.standby.Load() || !session.listening.CompareAndSwap(false, true) {
		return // another machine has the port (standby.go)
	}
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
					expired := sess == nil || now.Sub(sess.lastActive) > clientIdleTimeout
					s.udpMu.Unlock()
					if expired {
						delete(peers, ext)
						s.sendUDPClose(session.udpKey, id)
						s.closeOwnedUDPSession(session, id)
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
		if _, _, blocked := s.isBlocked(extAddr.IP.String()); blocked {
			continue
		}
		if !s.allowUDPDatagram(session, n) {
			continue
		}

		key := extAddr.String()
		peersMu.Lock()
		sessID, known := peers[key]
		peersMu.Unlock()
		if known {
			s.udpMu.Lock()
			live := s.udpSessions[sessID]
			known = live != nil && live.owner == session && live.inbound
			s.udpMu.Unlock()
			if !known {
				peersMu.Lock()
				delete(peers, key)
				peersMu.Unlock()
			}
		}

		if debugServerUDP {
			log.Printf("[server] inbound UDP %d bytes from peer %s on port %d (known=%v)", n, key, session.publicPort, known)
		}
		if !known {
			if !s.admitUDPSession(session, extAddr.IP.String()) {
				continue
			}
			id, gerr := tunnel.GenerateID()
			if gerr != nil {
				continue
			}
			sessID = id
			us := &udpServerSession{
				id:         sessID,
				owner:      session,
				clientKey:  session.udpKey,
				udpSecret:  session.udpSecret,
				inbound:    true,
				publicConn: pc,
				extAddr:    extAddr,
				lastActive: time.Now(),
				closed:     make(chan struct{}),
			}
			if !s.registerUDPSession(us) {
				continue
			}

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
		if us := s.udpSessions[sessID]; us != nil && us.owner == session {
			us.lastActive = time.Now()
		}
		s.udpMu.Unlock()

		payload := make([]byte, n)
		copy(payload, buf[:n])
		if err := s.sendUDPData(session.udpKey, sessID, payload); err != nil && debugServerUDP {
			log.Printf("[server] inbound UDP forward to client failed: %v", err)
		}
	}
}

func (s *server) handlePublicConnection(session *clientSession, publicConn net.Conn) {
	defer publicConn.Close()

	if session.linkPort > 0 {
		s.servePublicPool(session, publicConn)
		return
	}
	if session.openStream != nil {
		host, portStr, _ := net.SplitHostPort(publicConn.RemoteAddr().String())
		port, _ := strconv.ParseUint(portStr, 10, 32)
		if session.options != nil {
			// Owner options (w: allowlist) are final before any byte flows.
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			opts, err := session.options(ctx)
			cancel()
			if err != nil || !opts.AllowsIP(host) {
				return
			}
		}
		if session.observe != nil {
			session.observe(httpproxy.RequestLog{Time: time.Now(), Method: "TCP", URI: "connected", ClientIP: host})
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		stream, err := session.openStream(ctx, host, uint32(port))
		cancel()
		if err != nil {
			s.logOnce(fmt.Sprintf("[ssh] %s: cannot open stream: %v", session.clientID, err), "ssh_stream_"+session.clientID, 15*time.Second)
			return
		}
		s.handleProxyStream(session, publicConn, stream)
		return
	}

	// Generate proxy ID
	proxyID, err := tunnel.GenerateID()
	if err != nil {
		log.Printf("[server] failed to generate proxy ID: %v", err)
		return
	}

	// Register waiter
	waitCh, err := s.registerProxyWaiter(session, proxyID)
	if err != nil {
		return
	}
	defer s.removeProxyWaiter(proxyID, waitCh)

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
	case <-session.done:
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

func (s *server) registerProxyWaiter(owner *clientSession, proxyID string) (chan net.Conn, error) {
	s.proxyMu.Lock()
	defer s.proxyMu.Unlock()
	select {
	case <-owner.done:
		return nil, errors.New("client disconnected")
	default:
	}
	if len(s.proxyWaiting) >= maxConnections {
		return nil, errors.New("too many pending tunnel streams")
	}
	pending := 0
	for _, candidate := range s.proxyOwners {
		if candidate == owner {
			pending++
		}
	}
	if pending >= 128 {
		return nil, errors.New("too many pending client streams")
	}
	if s.proxyOwners == nil {
		s.proxyOwners = make(map[string]*clientSession)
	}
	ch := make(chan net.Conn, 1)
	s.proxyWaiting[proxyID] = ch
	s.proxyOwners[proxyID] = owner
	return ch, nil
}

func (s *server) removeProxyWaiter(proxyID string, ch chan net.Conn) {
	s.proxyMu.Lock()
	if s.proxyWaiting[proxyID] == ch {
		delete(s.proxyWaiting, proxyID)
		delete(s.proxyOwners, proxyID)
	}
	// Dispatch and cleanup share the lock: a response racing a timeout is
	// either received by the waiter or closed here, never leaked in a buffer.
	select {
	case conn := <-ch:
		if conn != nil {
			_ = conn.Close()
		}
	default:
	}
	s.proxyMu.Unlock()
}

func (s *server) dispatchProxyConnection(conn net.Conn, proxyID, key string) {
	s.proxyMu.Lock()
	ch, ok := s.proxyWaiting[proxyID]
	owner := s.proxyOwners[proxyID]
	if !ok || owner == nil || key == "" || subtle.ConstantTimeCompare([]byte(key), []byte(owner.key)) != 1 {
		s.proxyMu.Unlock()
		conn.Close()
		return
	}
	delete(s.proxyWaiting, proxyID)
	delete(s.proxyOwners, proxyID)
	owned := owner.ownStream(conn)
	if owned == nil {
		s.proxyMu.Unlock()
		conn.Close()
		return
	}
	select {
	case ch <- owned:
	default:
		owned.Close()
	}
	s.proxyMu.Unlock()
}

func (s *server) cancelProxyConnection(owner *clientSession, proxyID string) {
	s.proxyMu.Lock()
	ch, ok := s.proxyWaiting[proxyID]
	if ok && s.proxyOwners[proxyID] == owner {
		delete(s.proxyWaiting, proxyID)
		delete(s.proxyOwners, proxyID)
	} else {
		ok = false
	}

	if ok {
		// Signal cancellation by sending nil
		select {
		case ch <- nil:
		default:
		}
	}
	s.proxyMu.Unlock()
}

func (s *server) handleProxyRequest(session *clientSession, proxyID string) {
	// This is just a notification log if needed, logic is in handlePublicConnection
}

func (s *server) handleUDPOpen(session *clientSession, msg tunnel.Message) {
	if session.protocol != "udp" || msg.ID == "" || len(msg.ID) > 128 {
		return
	}
	select {
	case <-session.done:
		return
	default:
	}

	// Check rate limit for UDP session creation
	if !s.admitUDPSession(session, session.remoteIP) {
		s.logOnce("[server] UDP session creation rate or capacity limit reached", "udp_session_limit", 10*time.Second)
		return
	}

	// Parse remote address
	remoteAddr := strings.TrimSpace(msg.RemoteAddr)
	if remoteAddr == "" || len(remoteAddr) > 512 {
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
	if addr.Port <= 0 || !udpIP.IsGlobalUnicast() || udpIP.IsLoopback() || udpIP.IsPrivate() || udpIP.IsLinkLocalUnicast() || udpIP.IsLinkLocalMulticast() {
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
		owner:      session,
		clientKey:  session.udpKey,
		udpSecret:  session.udpSecret,
		conn:       conn,
		remoteAddr: addr,
		closed:     make(chan struct{}),
	}

	if !s.registerUDPSession(udpSession) {
		_ = conn.Close()
		return
	}

	go s.readFromUDPRemote(udpSession)
	log.Printf("[server] UDP session %s opened for %s", msg.ID, remoteAddr)
}

func (s *server) closeOwnedUDPSession(owner *clientSession, id string) {
	s.udpMu.Lock()
	session := s.udpSessions[id]
	if session != nil && session.owner == owner {
		s.removeUDPSessionLocked(session)
	} else {
		session = nil
	}
	s.udpMu.Unlock()
	if session != nil {
		session.Close()
	}
}

func (s *server) handleUDPClose(sessionID string) {
	s.udpMu.Lock()
	session := s.udpSessions[sessionID]
	if session != nil {
		s.removeUDPSessionLocked(session)
	}
	s.udpMu.Unlock()

	if session != nil {
		session.Close()
		log.Printf("[server] UDP session %s closed", sessionID)
	}
}

func (s *server) closeUDPInstance(session *udpServerSession) {
	s.udpMu.Lock()
	s.removeUDPSessionLocked(session)
	s.udpMu.Unlock()
	session.Close()
}

func (s *server) readFromUDPRemote(session *udpServerSession) {
	defer s.closeUDPInstance(session)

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
		if !s.allowUDPDatagram(session.owner, n) {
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

		// Handling is synchronous and decrypts into a separate buffer. Reuse the
		// datagram buffer rather than allocating for unauthenticated flood traffic.
		s.handleUDPControlPacket(buf[:n], addr)
	}
}

func (s *server) handleUDPControlPacket(packet []byte, addr *net.UDPAddr) {
	if len(packet) < 67 || addr == nil || binary.BigEndian.Uint16(packet[1:3]) != 64 {
		return
	}

	msgType := packet[0]
	if msgType < udpMsgHandshake || msgType > udpMsgPong {
		return
	}
	if _, _, blocked := s.isBlocked(addr.IP.String()); blocked {
		return
	}
	key, idx, ok := decodeUDPField(packet, 1)
	if !ok || key == "" {
		return
	}
	s.udpMu.Lock()
	client := s.udpClients[key]
	if client != nil && !s.allowUDPAuthenticationLocked(len(packet)) {
		client = nil
	}
	s.udpMu.Unlock()
	if client == nil {
		return
	}
	select {
	case <-client.done:
		return
	default:
	}
	id := ""
	if msgType != udpMsgHandshake {
		id, idx, ok = decodeUDPField(packet, idx)
		if !ok || len(id) > 128 {
			return
		}
	}
	payload, err := tunnel.DecryptUDPPacket(client.udpSecret, msgType, id, packet[idx:])
	if err != nil {
		return
	}
	// Only authenticated packets may create or move a return address.
	s.udpMu.Lock()
	if s.udpClients[key] != client {
		s.udpMu.Unlock()
		return
	}
	select {
	case <-client.done:
		s.udpMu.Unlock()
		return
	default:
	}
	// Checking capacity without spending tokens first keeps excess authenticated
	// packets out of the bounded replay cache. Replay rejection itself must not
	// spend the legitimate client's packet or byte budget.
	if !hasUDPDatagramCapacityLocked(client, len(packet)) || !client.udpReplay.Accept(packet[idx:]) || !allowUDPDatagramLocked(client, len(packet)) {
		s.udpMu.Unlock()
		return
	}
	s.udpClientAddrs[key] = addr
	s.udpMu.Unlock()

	switch msgType {
	case udpMsgHandshake:
		_ = s.sendUDPResponse(addr, udpMsgHandshake, key, "", nil)
	case udpMsgData:
		if id == "" {
			return
		}
		s.handleUDPDataFromClient(key, id, payload, addr)
	case udpMsgClose:
		if id == "" {
			return
		}
		s.closeOwnedUDPSession(client, id)
	case udpMsgPing:
		_ = s.sendUDPResponse(addr, udpMsgPong, key, "", payload)
	}
}

func (s *server) handleUDPDataFromClient(clientKey, sessionID string, payload []byte, clientAddr *net.UDPAddr) {
	s.udpMu.Lock()
	session := s.udpSessions[sessionID]
	if session == nil || session.clientKey != clientKey {
		s.udpMu.Unlock()
		return
	}

	// Update client address for return traffic
	if session.clientAddr == nil || session.clientAddr.String() != clientAddr.String() {
		session.clientAddr = clientAddr
	}
	session.lastActive = time.Now()
	s.udpMu.Unlock()

	// Inbound session: reply goes back out the public socket to the external peer.
	if session.inbound {
		if session.publicConn == nil || session.extAddr == nil {
			return
		}
		if _, err := session.publicConn.WriteToUDP(payload, session.extAddr); err != nil {
			if debugServerUDP {
				log.Printf("[server] failed to write UDP to peer for session %s: %v", sessionID, err)
			}
			s.closeUDPInstance(session)
		}
		return
	}

	// Outbound session: forward to the dialed remote.
	if session.conn == nil {
		return
	}
	if _, err := session.conn.Write(payload); err != nil {
		log.Printf("[server] failed to write UDP to remote for session %s: %v", sessionID, err)
		s.closeUDPInstance(session)
	}
}

func (s *server) sendUDPData(clientKey, sessionID string, payload []byte) error {
	s.udpMu.Lock()
	session := s.udpSessions[sessionID]
	if session == nil || session.clientKey != clientKey {
		s.udpMu.Unlock()
		return errors.New("udp session not found")
	}

	// Resolve where to send: the session's learned client addr, or the last
	// known UDP control addr for this client (needed for inbound sessions
	// before the client has replied on this particular session).
	dst := session.clientAddr
	if dst == nil {
		dst = s.udpClientAddrs[clientKey]
	}
	s.udpMu.Unlock()
	if debugServerUDP {
		log.Printf("[server] sendUDPData session=%s dst=%v", sessionID, dst)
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
	return s.writeUDP(msgType, key, id, payload, addr)
}

func (s *server) writeUDP(msgType byte, key, id string, payload []byte, addr *net.UDPAddr) error {
	if s.udpServer == nil {
		return errors.New("UDP server not available")
	}
	s.udpMu.Lock()
	client := s.udpClients[key]
	s.udpMu.Unlock()
	if client == nil {
		return errors.New("UDP client disconnected")
	}
	// Bind the server-to-client direction, preventing reflected server packets
	// from authenticating as client traffic under the shared session secret.
	encrypted, err := tunnel.EncryptUDPPacket(client.udpSecret, msgType|0x80, id, payload)
	if err != nil {
		return err
	}

	buf := buildUDPMessage(msgType, key, id, encrypted)
	_, err = s.udpServer.WriteToUDP(buf, addr)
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
	defer s.eventTunnelOpen(session)
	s.clientsMu.Lock()
	s.clients[session.clientID] = session
	s.udpMu.Lock()
	if s.udpClients == nil {
		s.udpClients = make(map[string]*clientSession)
	}
	s.udpClients[session.udpKey] = session
	s.udpMu.Unlock()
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
		if session.publicPort > 0 && session.key != "" && !session.ephemeral {
			_ = s.reservations.ReservePort(session.key, session.publicPort, ttlFor(session))
		}
		if session.protocol == "http" && session.subdomain != "" && session.key != "" && !session.ephemeral {
			_ = s.reservations.ReserveSubdomain(session.key, session.subdomain, ttlFor(session))
		}
		s.eventTunnelClose(session)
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
	if session.linkPort > 0 && !session.standby.Load() {
		go s.promoteStandby(session.linkPort, session.protocol)
	}
}

func (s *server) logOnce(message, key string, cooldown ...time.Duration) {
	if message == "" || key == "" {
		return
	}
	if len(key) > 128 {
		key = key[:128]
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
	if s.throttledLogs == nil {
		s.throttledLogs = make(map[string]time.Time)
	}
	if !ok && len(s.throttledLogs) >= maxThrottledLogKeys {
		// Address churn must not turn each rejected log key into a full-map
		// scan while holding the logging mutex.
		if now.Sub(s.throttleSweep) >= time.Minute {
			s.throttleSweep = now
			cutoff := now.Add(-10 * time.Minute)
			deleted := 0
			for existing, seen := range s.throttledLogs {
				if seen.Before(cutoff) {
					delete(s.throttledLogs, existing)
					deleted++
				}
			}
			if deleted > 0 {
				s.throttledLogs = compactMap(s.throttledLogs, deleted)
			}
		}
		if len(s.throttledLogs) >= maxThrottledLogKeys {
			s.throttleMu.Unlock()
			return
		}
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
		streams := make([]*ownedConn, 0, len(session.streams))
		for stream := range session.streams {
			streams = append(streams, stream)
		}
		session.mu.Unlock()
		for _, stream := range streams {
			_ = stream.Close()
		}

		// Forget this client's UDP control address.
		if session.server != nil && session.udpKey != "" {
			session.server.udpMu.Lock()
			delete(session.server.udpClientAddrs, session.udpKey)
			delete(session.server.udpClients, session.udpKey)
			var closed []*udpServerSession
			for _, udp := range session.server.udpSessions {
				if udp.owner == session {
					session.server.removeUDPSessionLocked(udp)
					closed = append(closed, udp)
				}
			}
			session.server.udpMu.Unlock()
			for _, udp := range closed {
				udp.Close()
			}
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
	s.lifecycleMu.Lock()
	listener, udpServer, httpServer, sshGW := s.listener, s.udpServer, s.httpServer, s.sshGateway
	s.lifecycleMu.Unlock()
	if sshGW != nil {
		log.Println("[server] closing SSH gateway")
		sshGW.close()
	}
	if listener != nil {
		log.Println("[server] closing tunnel listener")
		listener.Close()
	}
	if udpServer != nil {
		log.Println("[server] closing UDP listener")
		udpServer.Close()
	}
	if httpServer != nil {
		log.Println("[server] closing dashboard listener")
		_ = httpServer.Shutdown(ctx)
	}

	// 2. Disconnect and persist active clients
	s.clientsMu.Lock()
	log.Printf("[server] disconnecting %d clients (addresses reserved for reconnect)", len(s.clients))
	for _, client := range s.clients {
		if client.notify != nil {
			client.notify("Server is restarting. Please reconnect in a moment.")
		}
		if client.ephemeral {
			client.Close()
			continue
		}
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
