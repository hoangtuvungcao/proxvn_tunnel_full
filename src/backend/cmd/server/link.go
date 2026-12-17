package main

// Optional link with NovaWAF (the L7 WAF). ProxVN runs fine without it; when
// an administrator turns it on, NovaWAF can:
//
//   - provision "origin tunnels": a hidden account, an API key and a random
//     subdomain per protected site. The site's origin runs `proxvn http` or
//     `ssh -R` with that key and needs no open inbound port. These tunnels
//     are edge-only: a request without a valid NovaWAF edge signature sees
//     "tunnel offline", so visitors cannot go around the WAF.
//   - provision "L4 apps": a hidden account with a fixed public TCP/UDP port,
//     protected by the L4 shield like every other tunnel port.
//   - read the L4 shield status.
//
// Management calls are signed with the link key (HMAC-SHA256, versioned,
// 120 s window, replay cache). Edges sign each request with a key derived
// from it, so an edge cannot call the management API. Turning the link off
// never deletes anything: resources are suspended and come back unchanged
// when the link is re-enabled.

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"proxvn/backend/internal/database"
	httpproxy "proxvn/backend/internal/http"
	"proxvn/backend/internal/models"
	"proxvn/backend/internal/shield"
	"proxvn/backend/internal/tunnel"
)

const (
	linkSettingsKey = "novawaf_link"
	linkVersion     = 1
	linkWindow      = 120 // seconds either side for signatures
	linkMaxBody     = 64 << 10
	linkMaxRes      = 20000
)

const (
	linkModeActive   = "active"
	linkModePaused   = "paused"
	linkModeRevoking = "revoking"
	linkModeOff      = "off"
)

type linkSettings struct {
	Mode      string `json:"mode"`
	Key       string `json:"key"`
	PrevKey   string `json:"prev_key,omitempty"`
	PrevUntil int64  `json:"prev_until,omitempty"`
	Peer      string `json:"peer"`
	RevokeAt  int64  `json:"revoke_at,omitempty"`
	GraceDays int    `json:"grace_days"`
}

type linkResource struct {
	Ref       string `json:"ref"`
	Kind      string `json:"kind"` // origin | l4
	UserID    string `json:"-"`
	Subdomain string `json:"subdomain,omitempty"`
	Protocol  string `json:"protocol,omitempty"`
	Port      int    `json:"port,omitempty"`
	State     string `json:"state"` // active | suspended
	Created   int64  `json:"created"`
}

type linkState struct {
	mu       sync.Mutex
	settings linkSettings
	byRef    map[string]*linkResource
	byUser   map[string]*linkResource
	ports    map[int]string // fixed L4 port -> owner user id
	seen     map[string]int64
	lastCall int64
}

var linkRefRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

const linkSchema = `CREATE TABLE IF NOT EXISTS link_resources (
	ref TEXT PRIMARY KEY,
	kind TEXT NOT NULL CHECK (kind IN ('origin','l4')),
	user_id TEXT NOT NULL,
	subdomain TEXT NOT NULL DEFAULT '',
	protocol TEXT NOT NULL DEFAULT '',
	port INTEGER NOT NULL DEFAULT 0,
	state TEXT NOT NULL DEFAULT 'active',
	created INTEGER NOT NULL
)`

func (s *server) startLink() {
	if s.link != nil {
		return
	}
	l := &linkState{byRef: map[string]*linkResource{}, byUser: map[string]*linkResource{}, ports: map[int]string{}, seen: map[string]int64{}}
	s.link = l
	if s.db == nil {
		return
	}
	if _, err := s.db.GetDB().Exec(linkSchema); err != nil {
		log.Printf("[link] schema: %v", err)
		return
	}
	_, _ = s.db.GetSetting(linkSettingsKey, &l.settings)
	rows, err := s.db.GetDB().Query(`SELECT ref, kind, user_id, subdomain, protocol, port, state, created FROM link_resources`)
	if err != nil {
		log.Printf("[link] load: %v", err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		r := &linkResource{}
		if err := rows.Scan(&r.Ref, &r.Kind, &r.UserID, &r.Subdomain, &r.Protocol, &r.Port, &r.State, &r.Created); err == nil {
			l.index(r)
		}
	}
	go s.linkRevokeLoop()
}

func (l *linkState) index(r *linkResource) {
	l.byRef[r.Ref] = r
	l.byUser[r.UserID] = r
	if r.Kind == "l4" && r.Port > 0 {
		l.ports[r.Port] = r.UserID
	}
}

func (l *linkState) unindex(r *linkResource) {
	delete(l.byRef, r.Ref)
	delete(l.byUser, r.UserID)
	if r.Kind == "l4" {
		delete(l.ports, r.Port)
	}
}

func (s *server) saveLinkSettings() {
	if s.db != nil {
		_ = s.db.SetSetting(linkSettingsKey, s.link.settings)
	}
}

// ---------------------------------------------------------------- policy

// linkPolicy applies a link resource's rules to a session that authenticated
// with its key: the right protocol, the fixed subdomain or port, edge-only
// for origins. Non-link accounts are untouched.
func (s *server) linkPolicy(session *clientSession, sub *string, port *int) error {
	if s.link == nil || session.userID == "" {
		return nil
	}
	l := s.link
	l.mu.Lock()
	r := l.byUser[session.userID]
	var res linkResource
	if r != nil {
		res = *r
	}
	l.mu.Unlock()
	if r == nil {
		return nil
	}
	if res.State != "active" {
		return errors.New("this protected service is suspended — contact your provider")
	}
	session.pool = "link:" + res.UserID
	session.ephemeral = true // the address is fixed: nothing to reserve
	switch res.Kind {
	case "origin":
		if session.protocol != "http" || session.passthrough {
			return errors.New("this key is for a protected website origin: use `proxvn http <port>` or ssh -R " + res.Subdomain + ":80:localhost:<port>")
		}
		*sub = res.Subdomain
		session.edgeOnly = true
		if s.db != nil {
			if owner, err := s.db.GetSubdomainOwner(res.Subdomain); err == nil && owner == "" {
				_ = s.db.ClaimSubdomain(res.UserID, res.Subdomain)
			}
		}
	case "l4":
		if session.protocol != res.Protocol {
			return fmt.Errorf("this key is for a %s application: use `proxvn %s <local port>`", strings.ToUpper(res.Protocol), res.Protocol)
		}
		*port = res.Port
		session.linkPort = res.Port
	}
	return nil
}

// EdgeOnly marks origin tunnels that accept only signed WAF traffic.
func (c *clientSession) EdgeOnly() bool { return c.edgeOnly }

// linkPortOwner reports the account that owns a fixed L4 port.
func (s *server) linkPortOwner(port int) (string, bool) {
	if s.link == nil {
		return "", false
	}
	s.link.mu.Lock()
	defer s.link.mu.Unlock()
	u, ok := s.link.ports[port]
	return u, ok
}

// ---------------------------------------------------------------- keys

func newLinkKey() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "nwl1_" + base64.RawURLEncoding.EncodeToString(b), nil
}

func hmacHex(key, msg string) string {
	m := hmac.New(sha256.New, []byte(key))
	m.Write([]byte(msg))
	return hex.EncodeToString(m.Sum(nil))
}

// EdgeKey is what WAF edges hold: derived from the link key, so an edge can
// sign requests but cannot call the management API.
func EdgeKey(linkKey string) string { return hmacHex(linkKey, "proxvn-edge-v1") }

func (l *linkState) keys(now int64) []string {
	out := []string{}
	if l.settings.Key != "" {
		out = append(out, l.settings.Key)
	}
	if l.settings.PrevKey != "" && now < l.settings.PrevUntil {
		out = append(out, l.settings.PrevKey)
	}
	return out
}

// linkEdgeGate verifies "<unix>.<hex>" = HMAC(edgeKey, sub \n unix).
func (s *server) linkEdgeGate(r *http.Request, sub string) bool {
	if s.link == nil {
		return false
	}
	v := r.Header.Get(httpproxy.EdgeHeader)
	ts, sig, ok := strings.Cut(v, ".")
	if !ok || len(ts) > 12 || len(sig) != 64 {
		return false
	}
	t, err := strconv.ParseInt(ts, 10, 64)
	now := time.Now().Unix()
	if err != nil || t < now-linkWindow || t > now+linkWindow {
		return false
	}
	l := s.link
	l.mu.Lock()
	mode := l.settings.Mode
	keys := l.keys(now)
	l.mu.Unlock()
	if mode == "" || mode == linkModeOff {
		return false
	}
	for _, k := range keys {
		want := hmacHex(EdgeKey(k), sub+"\n"+ts)
		if hmac.Equal([]byte(want), []byte(strings.ToLower(sig))) {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------- management API (NovaWAF → ProxVN)

func (s *server) linkAuth(c *gin.Context) {
	l := s.link
	if l == nil {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	now := time.Now().Unix()
	l.mu.Lock()
	mode := l.settings.Mode
	keys := l.keys(now)
	l.mu.Unlock()
	if mode == "" || mode == linkModeOff || len(keys) == 0 {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	if c.GetHeader("X-Link-Version") != strconv.Itoa(linkVersion) {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "unsupported link version", "version": linkVersion})
		return
	}
	ts, sig := c.GetHeader("X-Link-Time"), strings.ToLower(c.GetHeader("X-Link-Sig"))
	t, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || t < now-linkWindow || t > now+linkWindow || len(sig) != 64 {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "bad or expired signature"})
		return
	}
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, linkMaxBody+1))
	if err != nil || len(body) > linkMaxBody {
		c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{"error": "body too large"})
		return
	}
	c.Request.Body = io.NopCloser(bytes.NewReader(body))
	sum := sha256.Sum256(body)
	msg := c.Request.Method + "\n" + c.Request.URL.RequestURI() + "\n" + ts + "\n" + hex.EncodeToString(sum[:])
	ok := false
	for _, k := range keys {
		if hmac.Equal([]byte(hmacHex(k, msg)), []byte(sig)) {
			ok = true
		}
	}
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "bad or expired signature"})
		return
	}
	l.mu.Lock()
	if _, replay := l.seen[sig]; replay {
		l.mu.Unlock()
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "replayed request"})
		return
	}
	if len(l.seen) > 50000 {
		for k, exp := range l.seen {
			if exp < now {
				delete(l.seen, k)
			}
		}
	}
	l.seen[sig] = now + 2*linkWindow
	l.lastCall = now
	l.mu.Unlock()
	c.Next()
}

func (s *server) linkWritable(c *gin.Context) bool {
	s.link.mu.Lock()
	mode := s.link.settings.Mode
	s.link.mu.Unlock()
	if mode != linkModeActive {
		c.JSON(http.StatusConflict, gin.H{"error": "link is " + mode + ": changes are paused", "mode": mode})
		return false
	}
	return true
}

func (s *server) registerLinkRoutes(router *gin.Engine) {
	g := router.Group("/api/link/v1")
	g.Use(s.linkAuth)
	g.GET("/hello", func(c *gin.Context) {
		s.link.mu.Lock()
		mode := s.link.settings.Mode
		s.link.mu.Unlock()
		out := gin.H{"product": "proxvn", "version": linkVersion, "server_version": versionString(), "mode": mode,
			"base_domain": s.httpBaseDomain(), "tunnel_host": s.tunnelHost(), "tunnel_port": s.configuredTunnelPortSafe(),
			"l4_host": s.advertisedPublicHost(), "ssh": s.cfg != nil && (s.cfg.SSH.OnHTTPSPort || s.cfg.SSH.Port > 0)}
		if s.cfg != nil {
			if addr := strings.TrimSpace(s.cfg.Server.HTTPPlainAddr); addr != "" && addr != "off" {
				if host, port, err := net.SplitHostPort(addr); err == nil && (host == "127.0.0.1" || host == "::1" || host == "localhost") {
					out["edge_origin_local"] = "http://" + net.JoinHostPort(host, port)
				}
			}
		}
		out["shield"] = s.linkShieldSummary(c.Request.Context())
		c.JSON(http.StatusOK, out)
	})
	g.GET("/shield", func(c *gin.Context) { c.JSON(http.StatusOK, s.linkShieldSummary(c.Request.Context())) })
	g.GET("/resources", func(c *gin.Context) {
		s.link.mu.Lock()
		list := make([]linkResource, 0, len(s.link.byRef))
		for _, r := range s.link.byRef {
			list = append(list, *r)
		}
		s.link.mu.Unlock()
		out := make([]gin.H, 0, len(list))
		for _, r := range list {
			out = append(out, s.linkView(r, false))
		}
		c.JSON(http.StatusOK, gin.H{"resources": out})
	})
	g.GET("/origins/:ref", func(c *gin.Context) { s.linkGet(c, "origin") })
	g.GET("/l4/:ref", func(c *gin.Context) { s.linkGet(c, "l4") })
	g.PUT("/origins/:ref", func(c *gin.Context) { s.linkCreate(c, "origin") })
	g.PUT("/l4/:ref", func(c *gin.Context) { s.linkCreate(c, "l4") })
	g.POST("/origins/:ref/rotate", func(c *gin.Context) { s.linkRotate(c, "origin") })
	g.POST("/l4/:ref/rotate", func(c *gin.Context) { s.linkRotate(c, "l4") })
	g.DELETE("/origins/:ref", func(c *gin.Context) { s.linkDelete(c, "origin") })
	g.DELETE("/l4/:ref", func(c *gin.Context) { s.linkDelete(c, "l4") })
}

func versionString() string { return tunnel.Version }

func (s *server) linkShieldSummary(ctx context.Context) gin.H {
	if s.l4 == nil {
		return gin.H{"enabled": false}
	}
	s.l4.mu.Lock()
	enabled, mode := s.l4.settings.Enabled, s.l4.settings.Mode
	s.l4.mu.Unlock()
	out := gin.H{"enabled": enabled, "mode": mode}
	if enabled {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		if resp, err := s.l4.client.Do(ctx, shield.Request{Op: "status"}); err == nil && resp.Status != nil {
			var dropped uint64
			for _, v := range resp.Status.Counters {
				dropped += v.Packets
			}
			out["applied"] = resp.Status.Applied
			out["since"] = resp.Status.AppliedAt
			out["dropped"] = dropped
			out["banned"] = resp.Status.Banned
		} else {
			out["applied"] = false
		}
	}
	return out
}

// linkView describes a resource; the API key only when withKey is set.
func (s *server) linkView(r linkResource, withKey bool) gin.H {
	list := s.linkSessions(r)
	out := gin.H{"ref": r.Ref, "kind": r.Kind, "state": r.State, "created": r.Created, "connected": len(list) > 0,
		"connections": linkConnections(list), "max_connections": linkMaxConns}
	host := s.tunnelHost()
	switch r.Kind {
	case "origin":
		out["subdomain"] = r.Subdomain
		out["host"] = r.Subdomain + "." + s.httpBaseDomain()
	case "l4":
		out["protocol"], out["port"] = r.Protocol, r.Port
		out["public_host"] = s.advertisedPublicHost()
	}
	if withKey && s.db != nil {
		if u, err := s.db.GetUserByID(r.UserID); err == nil {
			out["api_key"] = u.APIKey
		}
	}
	out["tunnel_host"] = host
	out["tunnel_port"] = s.configuredTunnelPortSafe()
	return out
}

func (s *server) linkLookup(c *gin.Context, kind string) (linkResource, bool) {
	ref := c.Param("ref")
	if !linkRefRE.MatchString(ref) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid ref"})
		return linkResource{}, false
	}
	s.link.mu.Lock()
	r := s.link.byRef[ref]
	s.link.mu.Unlock()
	if r == nil || r.Kind != kind {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return linkResource{}, false
	}
	return *r, true
}

func (s *server) linkGet(c *gin.Context, kind string) {
	if r, ok := s.linkLookup(c, kind); ok {
		c.JSON(http.StatusOK, s.linkView(r, true))
	}
}

func randomLabel(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b)), nil
}

// linkCreate is idempotent: the same ref returns the existing resource.
func (s *server) linkCreate(c *gin.Context, kind string) {
	if s.db == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "accounts are not enabled on this server"})
		return
	}
	ref := c.Param("ref")
	if !linkRefRE.MatchString(ref) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid ref"})
		return
	}
	var body struct {
		Protocol string `json:"protocol"`
	}
	_ = c.ShouldBindJSON(&body)
	proto := strings.ToLower(strings.TrimSpace(body.Protocol))
	if kind == "l4" && proto != "tcp" && proto != "udp" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "protocol must be tcp or udp"})
		return
	}
	s.link.mu.Lock()
	existing := s.link.byRef[ref]
	count := len(s.link.byRef)
	s.link.mu.Unlock()
	if existing != nil {
		if existing.Kind != kind || (kind == "l4" && existing.Protocol != proto) {
			c.JSON(http.StatusConflict, gin.H{"error": "ref already used for another resource"})
			return
		}
		c.JSON(http.StatusOK, s.linkView(*existing, true))
		return
	}
	if !s.linkWritable(c) {
		return
	}
	if count >= linkMaxRes {
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "resource limit reached"})
		return
	}
	s.registrationMu.Lock()
	defer s.registrationMu.Unlock()

	label, err := randomLabel(5)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "random source failed"})
		return
	}
	u := &models.User{Username: "nwl-" + label, Email: "nwl-" + label + "@link.invalid", Password: "!", Role: models.UserRoleUser,
		APIKey: database.NewAPIKey(), EmailVerified: true, Lang: "en"}
	if err := s.db.CreateUser(u); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not create the account"})
		return
	}
	uid := database.NormID(u.ID.String())
	r := &linkResource{Ref: ref, Kind: kind, UserID: uid, State: "active", Created: time.Now().Unix()}
	cleanup := func() { _ = s.db.DeleteUser(uid) }
	switch kind {
	case "origin":
		ok := false
		for i := 0; i < 8 && !ok; i++ {
			l, err := randomLabel(6)
			if err != nil {
				break
			}
			sub := "o-" + l[:10]
			if !httpproxy.ValidateSubdomain(sub) || (s.httpProxy != nil && (s.httpProxy.IsReserved(sub) || s.httpProxy.IsRegistered(sub))) {
				continue
			}
			if err := s.db.ClaimSubdomain(uid, sub); err == nil {
				r.Subdomain, ok = sub, true
			}
		}
		if !ok {
			cleanup()
			c.JSON(http.StatusInternalServerError, gin.H{"error": "could not allocate a subdomain"})
			return
		}
	case "l4":
		r.Protocol = proto
		port, ok := s.ports.pickFree(func(p int) bool {
			if _, taken := s.linkPortOwner(p); taken {
				return true
			}
			other, err := s.reservations.IsPortReservedByOther(p, "")
			return err != nil || other
		})
		if !ok {
			cleanup()
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "no free public port"})
			return
		}
		r.Port = port
	}
	if _, err := s.db.GetDB().Exec(`INSERT INTO link_resources (ref, kind, user_id, subdomain, protocol, port, state, created) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		r.Ref, r.Kind, r.UserID, r.Subdomain, r.Protocol, r.Port, r.State, r.Created); err != nil {
		if r.Subdomain != "" {
			_ = s.db.ReleaseSubdomain("", r.Subdomain)
		}
		cleanup()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not save the resource"})
		return
	}
	s.link.mu.Lock()
	s.link.index(r)
	s.link.mu.Unlock()
	events().add(serverEvent{Kind: "link", Message: fmt.Sprintf("NovaWAF link: %s %s created", kind, ref)})
	c.JSON(http.StatusCreated, s.linkView(*r, true))
}

func (s *server) kickUser(userID, why string) {
	s.clientsMu.RLock()
	var ids []string
	for id, c := range s.clients {
		if c.userID == userID {
			ids = append(ids, id)
		}
	}
	s.clientsMu.RUnlock()
	for _, id := range ids {
		s.clientsMu.RLock()
		c := s.clients[id]
		s.clientsMu.RUnlock()
		if c == nil {
			continue
		}
		if c.notify != nil {
			c.notify(why)
		}
		c.Close()
	}
}

func (s *server) linkRotate(c *gin.Context, kind string) {
	r, ok := s.linkLookup(c, kind)
	if !ok || !s.linkWritable(c) {
		return
	}
	if _, err := s.db.RegenerateAPIKey(r.UserID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not rotate the key"})
		return
	}
	s.kickUser(r.UserID, "The key for this protected service was replaced.")
	c.JSON(http.StatusOK, s.linkView(r, true))
}

func (s *server) linkDelete(c *gin.Context, kind string) {
	r, ok := s.linkLookup(c, kind)
	if !ok || !s.linkWritable(c) {
		return
	}
	s.kickUser(r.UserID, "This protected service was removed.")
	if _, err := s.db.GetDB().Exec(`DELETE FROM link_resources WHERE ref = ?`, r.Ref); err != nil && !errors.Is(err, sql.ErrNoRows) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not delete"})
		return
	}
	if r.Subdomain != "" {
		_ = s.db.ReleaseSubdomain("", r.Subdomain)
	}
	_ = s.db.DeleteUser(r.UserID)
	s.link.mu.Lock()
	if cur := s.link.byRef[r.Ref]; cur != nil {
		s.link.unindex(cur)
	}
	s.link.mu.Unlock()
	// a machine may have reconnected, or been half way in, while the key was
	// still there; the account is gone now, so nothing else can match
	s.kickUser(r.UserID, "This protected service was removed.")
	time.AfterFunc(5*time.Second, func() { s.kickUser(r.UserID, "This protected service was removed.") })
	if r.Kind == "l4" && s.ports != nil {
		s.ports.release(r.Port, "")
	}
	events().add(serverEvent{Kind: "link", Message: fmt.Sprintf("NovaWAF link: %s %s removed", kind, r.Ref)})
	c.JSON(http.StatusOK, gin.H{"deleted": true})
}

// setLinkState suspends or re-activates every link resource.
func (s *server) setLinkState(state string) int {
	s.link.mu.Lock()
	var users []string
	for _, r := range s.link.byRef {
		if r.State != state {
			r.State = state
			users = append(users, r.UserID)
		}
	}
	s.link.mu.Unlock()
	if s.db != nil {
		_, _ = s.db.GetDB().Exec(`UPDATE link_resources SET state = ?`, state)
	}
	if state == "suspended" {
		for _, u := range users {
			s.kickUser(u, "This protected service is suspended.")
		}
	}
	return len(users)
}

func (s *server) linkRevokeLoop() {
	for {
		time.Sleep(time.Minute)
		if s.shutdown.Load() {
			return
		}
		s.link.mu.Lock()
		due := s.link.settings.Mode == linkModeRevoking && s.link.settings.RevokeAt > 0 && time.Now().Unix() >= s.link.settings.RevokeAt
		if due {
			s.link.settings.Mode = linkModeOff
			s.link.settings.RevokeAt = 0
		}
		s.link.mu.Unlock()
		if due {
			s.saveLinkSettings()
			n := s.setLinkState("suspended")
			events().add(serverEvent{Kind: "link", Message: fmt.Sprintf("NovaWAF link turned off after the grace period; %d services suspended", n)})
		}
	}
}

// ---------------------------------------------------------------- admin (Console)

func (s *server) registerLinkAdmin(g *gin.RouterGroup) {
	g.GET("/link", func(c *gin.Context) {
		l := s.link
		l.mu.Lock()
		st := l.settings
		origins, apps, suspended := 0, 0, 0
		for _, r := range l.byRef {
			if r.Kind == "origin" {
				origins++
			} else {
				apps++
			}
			if r.State != "active" {
				suspended++
			}
		}
		last := l.lastCall
		l.mu.Unlock()
		mode := st.Mode
		if mode == "" {
			mode = linkModeOff
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{"mode": mode, "peer": st.Peer, "key_set": st.Key != "", "key_hint": maskSecret(st.Key),
			"prev_until": st.PrevUntil, "revoke_at": st.RevokeAt, "grace_days": st.GraceDays, "origins": origins, "apps": apps, "suspended": suspended,
			"last_call": last, "version": linkVersion, "tls_backend": strings.TrimSpace(os.Getenv("NOVAWAF_TLS_BACKEND"))}})
	})
	g.PUT("/link", func(c *gin.Context) {
		var body struct {
			Mode      string `json:"mode"`
			Peer      string `json:"peer"`
			GraceDays int    `json:"grace_days"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": say(c, "Dữ liệu không hợp lệ.", "Invalid request.")})
			return
		}
		body.Peer = strings.TrimSpace(body.Peer)
		if len(body.Peer) > 200 || (body.Peer != "" && !strings.HasPrefix(body.Peer, "https://") && !strings.HasPrefix(body.Peer, "http://127.0.0.1")) || strings.ContainsAny(body.Peer, "<>\"' ") {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": say(c, "Địa chỉ NovaWAF phải bắt đầu bằng https://", "The NovaWAF address must start with https://")})
			return
		}
		if body.GraceDays < 0 || body.GraceDays > 90 {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": say(c, "Thời gian chờ từ 0 đến 90 ngày.", "The grace period must be 0 to 90 days.")})
			return
		}
		l := s.link
		l.mu.Lock()
		prevMode := l.settings.Mode
		if prevMode == "" {
			prevMode = linkModeOff
		}
		var newKey string
		switch body.Mode {
		case linkModeActive:
			if l.settings.Key == "" {
				k, err := newLinkKey()
				if err != nil {
					l.mu.Unlock()
					c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "random source failed"})
					return
				}
				l.settings.Key, newKey = k, k
			}
			l.settings.RevokeAt = 0
		case linkModePaused:
			l.settings.RevokeAt = 0
		case linkModeRevoking:
			if prevMode == linkModeOff {
				l.mu.Unlock()
				c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": say(c, "Liên kết đang tắt.", "The link is already off.")})
				return
			}
			if prevMode != linkModeRevoking {
				l.settings.RevokeAt = time.Now().Add(time.Duration(body.GraceDays) * 24 * time.Hour).Unix()
			}
		case linkModeOff:
			l.settings.RevokeAt = 0
		default:
			l.mu.Unlock()
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": say(c, "Chế độ không hợp lệ.", "Invalid mode.")})
			return
		}
		l.settings.Mode, l.settings.Peer, l.settings.GraceDays = body.Mode, body.Peer, body.GraceDays
		l.mu.Unlock()
		s.saveLinkSettings()
		switch {
		case body.Mode == linkModeOff:
			s.setLinkState("suspended")
		case body.Mode == linkModeActive && prevMode == linkModeOff:
			s.setLinkState("active")
		}
		events().add(serverEvent{Kind: "link", User: c.GetString("username"), Message: fmt.Sprintf("NovaWAF link: %s → %s", prevMode, body.Mode)})
		out := gin.H{"success": true}
		if newKey != "" {
			out["data"] = gin.H{"key": newKey}
		}
		c.JSON(http.StatusOK, out)
	})
	g.POST("/link/key", func(c *gin.Context) {
		k, err := newLinkKey()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "random source failed"})
			return
		}
		l := s.link
		l.mu.Lock()
		if l.settings.Key != "" {
			l.settings.PrevKey, l.settings.PrevUntil = l.settings.Key, time.Now().Add(24*time.Hour).Unix()
		}
		l.settings.Key = k
		l.mu.Unlock()
		s.saveLinkSettings()
		events().add(serverEvent{Kind: "link", User: c.GetString("username"), Message: "NovaWAF link key replaced (old key valid 24 h)"})
		c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{"key": k}})
	})
}

// externalTLS hands port-443 connections for names ProxVN does not own to
// the WAF edge (NOVAWAF_TLS_BACKEND), after the blocklist check.
func (s *server) externalTLS(backend string) func(net.Conn, string) bool {
	return func(c net.Conn, _ string) bool {
		ip := remoteIPOf(c.RemoteAddr())
		if _, _, blocked := s.isBlocked(ip); blocked {
			_ = c.Close()
			return true
		}
		return httpproxy.RelayTCP(c, backend, 30*time.Second)
	}
}
