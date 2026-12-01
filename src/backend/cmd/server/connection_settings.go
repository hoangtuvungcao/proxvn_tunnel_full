package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"proxvn/backend/internal/database"
)

// Connection settings advertise where clients should connect. They deliberately
// do not change listener addresses, load certificates or accept private keys.
type connectionSettings struct {
	TunnelHost     string `json:"tunnel_host"`
	TunnelPort     int    `json:"tunnel_port"`
	PublicHost     string `json:"public_host"`
	CurrentCertPin string `json:"current_cert_pin"`
	NextCertPin    string `json:"next_cert_pin"`
}

// Raw fields distinguish omitted values from null, which is never a valid
// setting. A partial update is merged while holding the store's write lock.
type connectionSettingsPatch struct {
	TunnelHost     json.RawMessage `json:"tunnel_host"`
	TunnelPort     json.RawMessage `json:"tunnel_port"`
	PublicHost     json.RawMessage `json:"public_host"`
	CurrentCertPin json.RawMessage `json:"current_cert_pin"`
	NextCertPin    json.RawMessage `json:"next_cert_pin"`
}

type connectionSettingsStore struct {
	mu      sync.RWMutex
	cur     connectionSettings
	db      *database.Database
	loadErr bool
}

type connectionSettingsValidationError struct{ message string }

func (e *connectionSettingsValidationError) Error() string { return e.message }

func invalidConnectionSetting(message string) error {
	return &connectionSettingsValidationError{message: message}
}

func normalizeConnectionHost(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	if ip := net.ParseIP(value); ip != nil {
		return ip.String(), nil
	}
	value = strings.TrimSuffix(value, ".")
	if value == "" || len(value) > 253 {
		return "", invalidConnectionSetting("Host phải là tên miền hoặc địa chỉ IP hợp lệ, không kèm giao thức, đường dẫn hay cổng")
	}
	for _, label := range strings.Split(value, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", invalidConnectionSetting("Host chứa nhãn tên miền không hợp lệ")
		}
		for _, ch := range label {
			if (ch < 'a' || ch > 'z') && (ch < '0' || ch > '9') && ch != '-' {
				return "", invalidConnectionSetting("Host phải là tên miền hoặc địa chỉ IP hợp lệ, không kèm giao thức, đường dẫn hay cổng")
			}
		}
	}
	return value, nil
}

func normalizeConnectionPin(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	if len(value) != 64 {
		return "", invalidConnectionSetting("Cert pin SHA-256 phải có đúng 64 ký tự hex")
	}
	if value != strings.ToLower(value) {
		return "", invalidConnectionSetting("Cert pin SHA-256 phải dùng chữ hex thường")
	}
	if _, err := hex.DecodeString(value); err != nil {
		return "", invalidConnectionSetting("Cert pin SHA-256 phải có đúng 64 ký tự hex")
	}
	return value, nil
}

func validateConnectionSettings(value *connectionSettings) error {
	var err error
	if value.TunnelHost, err = normalizeConnectionHost(value.TunnelHost); err != nil {
		return err
	}
	if value.PublicHost, err = normalizeConnectionHost(value.PublicHost); err != nil {
		return err
	}
	if value.TunnelPort < 1 || value.TunnelPort > 65535 {
		return invalidConnectionSetting("Cổng tunnel phải từ 1 đến 65535")
	}
	if value.CurrentCertPin, err = normalizeConnectionPin(value.CurrentCertPin); err != nil {
		return err
	}
	if value.NextCertPin, err = normalizeConnectionPin(value.NextCertPin); err != nil {
		return err
	}
	if value.CurrentCertPin != "" && value.NextCertPin == value.CurrentCertPin {
		return invalidConnectionSetting("Cert pin kế tiếp phải khác cert pin hiện tại")
	}
	return nil
}

func decodeConnectionSettingsPatch(body []byte) (connectionSettingsPatch, error) {
	var patch connectionSettingsPatch
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return patch, invalidConnectionSetting("Cấu hình kết nối phải là một JSON object")
	}
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	if _, err := decoder.Token(); err != nil {
		return patch, invalidConnectionSetting("JSON cấu hình kết nối không hợp lệ")
	}
	fields := map[string]*json.RawMessage{
		"tunnel_host": &patch.TunnelHost, "tunnel_port": &patch.TunnelPort, "public_host": &patch.PublicHost,
		"current_cert_pin": &patch.CurrentCertPin, "next_cert_pin": &patch.NextCertPin,
	}
	seen := make(map[string]bool, len(fields))
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return patch, invalidConnectionSetting("JSON cấu hình kết nối không hợp lệ")
		}
		key, ok := token.(string)
		if !ok || fields[key] == nil || seen[key] {
			return patch, invalidConnectionSetting("JSON chứa trường cấu hình không được hỗ trợ hoặc bị lặp")
		}
		seen[key] = true
		if err := decoder.Decode(fields[key]); err != nil {
			return patch, invalidConnectionSetting("JSON cấu hình kết nối không hợp lệ")
		}
	}
	if _, err := decoder.Token(); err != nil {
		return patch, invalidConnectionSetting("JSON cấu hình kết nối không hợp lệ")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return patch, invalidConnectionSetting("Chỉ được gửi một JSON object")
	}
	return patch, nil
}

func (patch connectionSettingsPatch) apply(value connectionSettings) (connectionSettings, error) {
	for _, field := range []struct {
		name string
		raw  json.RawMessage
		dst  *string
	}{
		{"tunnel_host", patch.TunnelHost, &value.TunnelHost},
		{"public_host", patch.PublicHost, &value.PublicHost},
		{"current_cert_pin", patch.CurrentCertPin, &value.CurrentCertPin},
		{"next_cert_pin", patch.NextCertPin, &value.NextCertPin},
	} {
		if len(field.raw) == 0 {
			continue
		}
		if bytes.Equal(bytes.TrimSpace(field.raw), []byte("null")) || json.Unmarshal(field.raw, field.dst) != nil {
			return value, invalidConnectionSetting(field.name + " phải là chuỗi")
		}
	}
	if len(patch.TunnelPort) != 0 {
		if bytes.Equal(bytes.TrimSpace(patch.TunnelPort), []byte("null")) || json.Unmarshal(patch.TunnelPort, &value.TunnelPort) != nil {
			return value, invalidConnectionSetting("tunnel_port phải là số nguyên")
		}
	}
	if err := validateConnectionSettings(&value); err != nil {
		return value, err
	}
	return value, nil
}

func newConnectionSettingsStore(db *database.Database, defaults connectionSettings) *connectionSettingsStore {
	store := &connectionSettingsStore{db: db, cur: defaults}
	if err := validateConnectionSettings(&store.cur); err != nil {
		store.loadErr = true
	}
	if db == nil {
		return store
	}
	var raw json.RawMessage
	found, err := db.GetSetting("connection", &raw)
	if err == nil && !found {
		return store
	}
	if err == nil {
		var patch connectionSettingsPatch
		patch, err = decodeConnectionSettingsPatch(raw)
		if err == nil {
			var loaded connectionSettings
			loaded, err = patch.apply(defaults)
			if err == nil {
				store.cur, store.loadErr = loaded, false
				return store
			}
		}
	}
	// Do not publish defaults as a trusted migration target when saved state is
	// unreadable or invalid. An administrator can repair it with a valid update.
	store.loadErr = true
	log.Print("[connection] saved connection settings unavailable or invalid; public discovery disabled")
	return store
}

func (store *connectionSettingsStore) snapshot() (connectionSettings, bool) {
	store.mu.RLock()
	defer store.mu.RUnlock()
	return store.cur, !store.loadErr
}

func (store *connectionSettingsStore) update(patch connectionSettingsPatch) (connectionSettings, error) {
	store.mu.Lock()
	defer store.mu.Unlock()
	value, err := patch.apply(store.cur)
	if err != nil {
		return connectionSettings{}, err
	}
	if store.db != nil {
		if err := store.db.SetSetting("connection", value); err != nil {
			return connectionSettings{}, fmt.Errorf("persist connection settings: %w", err)
		}
	}
	store.cur, store.loadErr = value, false
	return value, nil
}

func (s *server) defaultConnectionSettings() connectionSettings {
	host := strings.TrimSpace(s.publicHost)
	if s.cfg != nil {
		host = s.tunnelHost()
	} else if configured := strings.TrimSpace(os.Getenv("TUNNEL_HOST")); configured != "" {
		host = configured
	}
	return connectionSettings{TunnelHost: host, TunnelPort: s.listenPort + 1, PublicHost: s.publicHost}
}

// The pointer is initialized before the HTTP router is published and remains
// immutable; the store synchronizes every subsequent read and update.
func (s *server) initConnectionSettings(db *database.Database) {
	if s.connectionSettings == nil {
		s.connectionSettings = newConnectionSettingsStore(db, s.defaultConnectionSettings())
	}
}

func (s *server) connectionConfig() connectionSettings {
	if s.connectionSettings == nil {
		return s.defaultConnectionSettings()
	}
	value, _ := s.connectionSettings.snapshot()
	return value
}

func (s *server) configuredTunnelPort() int { return s.connectionConfig().TunnelPort }

func (s *server) configuredTunnelAddress() string {
	value := s.connectionConfig()
	return net.JoinHostPort(value.TunnelHost, strconv.Itoa(value.TunnelPort))
}

func (s *server) advertisedPublicHost() string { return s.connectionConfig().PublicHost }

func (s *server) installedConnectionCertPin() string {
	if s.cfg == nil {
		return ""
	}
	pin, err := normalizeConnectionPin(s.controlCertPin())
	if err != nil {
		return ""
	}
	return pin
}

func connectionCertPins(value connectionSettings, installedPin string) []string {
	current := value.CurrentCertPin
	if current == "" {
		current = installedPin
	}
	current, err := normalizeConnectionPin(current)
	if err != nil || current == "" {
		return nil
	}
	pins := []string{current}
	if next, err := normalizeConnectionPin(value.NextCertPin); err == nil && next != "" && next != current {
		pins = append(pins, next)
	}
	return pins
}

func (s *server) configuredCertPins() []string {
	return connectionCertPins(s.connectionConfig(), s.installedConnectionCertPin())
}

func (s *server) configuredCurrentCertPin() string {
	pins := s.configuredCertPins()
	if len(pins) == 0 {
		return ""
	}
	return pins[0]
}

func (s *server) connectionDiscoveryURL() string {
	if s.cfg == nil && s.httpProxy == nil {
		return ""
	}
	host, err := normalizeConnectionHost(s.siteDomain())
	if err != nil {
		return ""
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	return "https://" + host + "/api/public/connection"
}

func (s *server) connectionSettingsView(value connectionSettings, healthy bool) gin.H {
	installed := s.installedConnectionCertPin()
	discoveryURL := s.connectionDiscoveryURL()
	return gin.H{
		"tunnel_host": value.TunnelHost, "tunnel_port": value.TunnelPort, "public_host": value.PublicHost,
		"current_cert_pin": value.CurrentCertPin, "next_cert_pin": value.NextCertPin,
		"installed_cert_pin": installed, "discovery_url": discoveryURL,
		"discovery_ready": healthy && discoveryURL != "" && len(connectionCertPins(value, installed)) > 0,
	}
}

func (s *server) registerPublicConnectionRoutes(group *gin.RouterGroup) {
	group.GET("/connection", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		if s.connectionSettings != nil {
			value, healthy := s.connectionSettings.snapshot()
			pins := connectionCertPins(value, s.installedConnectionCertPin())
			if healthy && validateConnectionSettings(&value) == nil && len(pins) != 0 {
				c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{
					"version": 1, "tunnel_addr": net.JoinHostPort(value.TunnelHost, strconv.Itoa(value.TunnelPort)), "cert_pins": pins,
				}})
				return
			}
		}
		c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "error": "Cấu hình kết nối chưa sẵn sàng"})
	})
}

func connectionAdminAllowed(c *gin.Context) bool {
	c.Header("Cache-Control", "no-store")
	if c.GetString("user_id") == "" {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"success": false, "error": "Authorization required"})
		return false
	}
	if c.GetString("role") != "admin" {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"success": false, "error": "Admin access required"})
		return false
	}
	return true
}

func (s *server) registerAdminConnectionRoutes(group *gin.RouterGroup) {
	group.GET("/connection-settings", func(c *gin.Context) {
		if !connectionAdminAllowed(c) {
			return
		}
		if s.connectionSettings == nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "error": "Cấu hình kết nối chưa sẵn sàng"})
			return
		}
		value, healthy := s.connectionSettings.snapshot()
		c.JSON(http.StatusOK, gin.H{"success": true, "data": s.connectionSettingsView(value, healthy)})
	})
	group.PUT("/connection-settings", func(c *gin.Context) {
		if !connectionAdminAllowed(c) {
			return
		}
		if s.connectionSettings == nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "error": "Cấu hình kết nối chưa sẵn sàng"})
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10))
		if err != nil {
			var sizeErr *http.MaxBytesError
			if errors.As(err, &sizeErr) {
				c.JSON(http.StatusRequestEntityTooLarge, gin.H{"success": false, "error": "Cấu hình kết nối tối đa 16 KiB"})
			} else {
				c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Không đọc được cấu hình kết nối"})
			}
			return
		}
		patch, err := decodeConnectionSettingsPatch(body)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
			return
		}
		value, err := s.connectionSettings.update(patch)
		if err != nil {
			var validationErr *connectionSettingsValidationError
			if errors.As(err, &validationErr) {
				c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": validationErr.Error()})
			} else {
				log.Print("[connection] unable to persist connection settings")
				c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "Không lưu được cấu hình kết nối"})
			}
			return
		}
		siteGeneration.Add(1)
		c.JSON(http.StatusOK, gin.H{"success": true, "data": s.connectionSettingsView(value, true)})
	})
}
