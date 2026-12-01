package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
)

// writePrivateJSON atomically replaces credential-bearing files with owner-only
// permissions, including when the existing file was accidentally world-readable.
func writePrivateJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".proxvn-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err = f.Write(append(data, '\n')); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(tmp, path); err != nil {
		return fmt.Errorf("replace private configuration: %w", err)
	}
	return nil
}

// ClientConfig holds default values that can be set from a config file so the
// client can be pointed at a different server / domain WITHOUT recompiling.
// Precedence at runtime:  command-line flags  >  config file  >  built-in defaults.
type ClientConfig struct {
	Server       string `json:"server"`                  // tunnel server address (host:port)
	Host         string `json:"host"`                    // local host to forward
	Port         int    `json:"port"`                    // local port to forward
	Proto        string `json:"proto"`                   // tcp | udp | http
	UI           bool   `json:"ui"`                      // enable TUI
	CertPin      string `json:"cert_pin"`                // optional server cert SHA256 pin
	DiscoveryURL string `json:"discovery_url,omitempty"` // stable HTTPS endpoint/pin discovery
	Insecure     bool   `json:"insecure"`                // skip TLS verify (testing only)
	Subdomain    string `json:"subdomain"`               // preferred HTTP subdomain
	Token        string `json:"token,omitempty"`         // account API key (proxvn login)
	Lang         string `json:"lang,omitempty"`          // ui language: en | vi
}

// defaultClientConfig returns the built-in defaults (used when no config file).
func defaultClientConfig() *ClientConfig {
	return &ClientConfig{
		Server: defaultServerAddr,
		Host:   defaultLocalHost,
		Port:   defaultLocalPort,
		Proto:  "tcp",
		UI:     true,
	}
}

// configSearchPaths returns the ordered list of locations to look for a config
// file. An explicit path (from --config or PROXVN_CONFIG) wins; otherwise the
// client looks next to the binary, in the working directory and in the user's
// home directory.
func configSearchPaths(explicit string) []string {
	var paths []string
	if explicit != "" {
		paths = append(paths, explicit)
		return paths
	}
	if env := strings.TrimSpace(os.Getenv("PROXVN_CONFIG")); env != "" {
		paths = append(paths, env)
	}
	if exe, err := os.Executable(); err == nil {
		paths = append(paths, filepath.Join(filepath.Dir(exe), "proxvn.json"))
	}
	paths = append(paths, "proxvn.json")
	if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths, filepath.Join(home, ".proxvn", "config.json"))
	}
	return paths
}

// preParseConfigFlag scans os.Args for --config / -config (=value or next arg)
// before the main flag set is defined, so the file can seed flag defaults.
func preParseConfigFlag(args []string) string {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case strings.HasPrefix(a, "--config="):
			return strings.TrimPrefix(a, "--config=")
		case strings.HasPrefix(a, "-config="):
			return strings.TrimPrefix(a, "-config=")
		case a == "--config" || a == "-config":
			if i+1 < len(args) {
				return args[i+1]
			}
		}
	}
	return ""
}

// hasConfigFile reports whether a client config file exists in the search path.
func hasConfigFile(explicit string) bool {
	for _, p := range configSearchPaths(explicit) {
		if p == "" {
			continue
		}
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return true
		}
	}
	return false
}

// loadClientConfigQuiet loads the config without logging (used before the
// UI language is known).
func loadClientConfigQuiet() *ClientConfig {
	cfg := &ClientConfig{}
	for _, p := range configSearchPaths(preParseConfigFlag(os.Args[1:])) {
		if b, err := os.ReadFile(p); err == nil { // #nosec G304 -- user's own config
			if json.Unmarshal(b, cfg) == nil {
				break
			}
		}
	}
	return cfg
}

// loadClientConfig builds the effective default config: built-in defaults
// overlaid with the first config file found (if any).
func loadClientConfig(explicit string) *ClientConfig {
	cfg := defaultClientConfig()
	for _, p := range configSearchPaths(explicit) {
		if p == "" {
			continue
		}
		// #nosec G304
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if err := json.Unmarshal(data, cfg); err != nil {
			log.Printf(T("[client] invalid config file %s: %v (ignored)", "[client] file cấu hình %s không hợp lệ: %v (bỏ qua)"), p, err)
			continue
		}
		log.Printf(T("[client] loaded config: %s", "[client] đã nạp cấu hình: %s"), p)
		break
	}
	// Guard against empty / invalid values from the file.
	if strings.TrimSpace(cfg.Server) == "" {
		cfg.Server = defaultServerAddr
	}
	if strings.TrimSpace(cfg.Host) == "" {
		cfg.Host = defaultLocalHost
	}
	if cfg.Port <= 0 || cfg.Port > 65535 {
		cfg.Port = defaultLocalPort
	}
	if cfg.Proto == "" {
		cfg.Proto = "tcp"
	}
	return cfg
}
