package http

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"log"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// CertManager locates the HTTPS certificate for the proxy.
type CertManager struct {
	certFile string
	keyFile  string
}

// NewCertManager creates a new certificate manager.
func NewCertManager() *CertManager { return &CertManager{} }

// LoadCertificate looks for a usable certificate in the usual places.
// Search order: TLS_CERT_FILE/TLS_KEY_FILE env for HTTPS (HTTPS_CERT_FILE /
// HTTPS_KEY_FILE), ./wildcard.*, $DATA_DIR/wildcard.*, Let's Encrypt.
func (cm *CertManager) LoadCertificate() error {
	type loc struct{ cert, key string }
	var locations []loc
	if c, k := os.Getenv("HTTPS_CERT_FILE"), os.Getenv("HTTPS_KEY_FILE"); c != "" && k != "" {
		locations = append(locations, loc{c, k})
	}
	locations = append(locations, loc{"wildcard.crt", "wildcard.key"}, loc{"ssl/wildcard.crt", "ssl/wildcard.key"})
	if dd := os.Getenv("DATA_DIR"); dd != "" {
		locations = append(locations, loc{filepath.Join(dd, "wildcard.crt"), filepath.Join(dd, "wildcard.key")})
	}
	if domain := strings.Trim(os.Getenv("HTTP_DOMAIN"), ". "); domain != "" {
		locations = append(locations,
			loc{fmt.Sprintf("/etc/letsencrypt/live/%s/fullchain.pem", domain), fmt.Sprintf("/etc/letsencrypt/live/%s/privkey.pem", domain)},
			loc{fmt.Sprintf("/etc/ssl/certs/%s.crt", domain), fmt.Sprintf("/etc/ssl/private/%s.key", domain)},
		)
	}
	for _, l := range locations {
		if _, err := tls.LoadX509KeyPair(l.cert, l.key); err == nil {
			cm.certFile, cm.keyFile = l.cert, l.key
			log.Printf("[cert] Loaded HTTPS certificate from: %s", l.cert)
			return nil
		}
	}
	return fmt.Errorf("no valid SSL certificate found")
}

// GenerateSelfSignedWildcard creates (once) a long-lived self-signed ECDSA
// certificate for domain and *.domain in dir. It is meant for origins behind
// Cloudflare with SSL mode "Full", where the edge presents the public cert.
func (cm *CertManager) GenerateSelfSignedWildcard(dir string, domains ...string) error {
	certFile := filepath.Join(dir, "wildcard.crt")
	keyFile := filepath.Join(dir, "wildcard.key")
	if _, err := tls.LoadX509KeyPair(certFile, keyFile); err == nil {
		cm.certFile, cm.keyFile = certFile, keyFile
		return nil
	}
	var names []string
	for _, d := range domains {
		d = strings.Trim(strings.ToLower(d), ". ")
		if d == "" {
			continue
		}
		names = append(names, d, "*."+d)
	}
	if len(names) == 0 {
		return fmt.Errorf("no domain for self-signed certificate")
	}
	if err := writeSelfSigned(certFile, keyFile, names, 10*365*24*time.Hour); err != nil {
		return err
	}
	cm.certFile, cm.keyFile = certFile, keyFile
	log.Printf("[cert] Generated self-signed wildcard certificate for %v (use Cloudflare SSL mode Full)", names)
	return nil
}

// GetCertFiles returns the paths to the certificate files.
func (cm *CertManager) GetCertFiles() (string, string, error) {
	if cm.certFile == "" || cm.keyFile == "" {
		return "", "", fmt.Errorf("certificate not loaded")
	}
	return cm.certFile, cm.keyFile, nil
}

// GetCertificateInfo returns information about the loaded certificate.
func (cm *CertManager) GetCertificateInfo() string {
	if cm.certFile == "" {
		return "No certificate loaded"
	}
	return fmt.Sprintf("Certificate: %s, Key: %s", filepath.Base(cm.certFile), filepath.Base(cm.keyFile))
}

// writeSelfSigned writes an ECDSA P-256 self-signed certificate. ECDSA keeps
// TLS handshakes cheap, which matters because every tunnel stream performs one.
func writeSelfSigned(certFile, keyFile string, dnsNames []string, validity time.Duration) error {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 62))
	tmpl := x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{Organization: []string{"ProxVN Tunnel"}, CommonName: dnsNames[0]},
		DNSNames:              dnsNames,
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(validity),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		return err
	}
	keyDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(certFile), 0o750); err != nil {
		return err
	}
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		return err
	}
	return os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644) // #nosec G306 -- public cert
}

// WriteSelfSignedCert is exported for the tunnel control listener.
func WriteSelfSignedCert(certFile, keyFile string, names []string) error {
	if len(names) == 0 {
		names = []string{"proxvn-tunnel"}
	}
	return writeSelfSigned(certFile, keyFile, names, 10*365*24*time.Hour)
}

// CertReloader serves a certificate from disk and picks up renewals
// (e.g. certbot) without a restart.
type CertReloader struct {
	certFile, keyFile string
	mu                sync.RWMutex
	checkMu           sync.Mutex
	cert              *tls.Certificate
	modTime           time.Time
	lastCheck         time.Time
}

// NewCertReloader loads certFile/keyFile and reloads them when they change.
func NewCertReloader(certFile, keyFile string) (*CertReloader, error) {
	r := &CertReloader{certFile: certFile, keyFile: keyFile}
	if err := r.reload(); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *CertReloader) reload() error {
	c, err := tls.LoadX509KeyPair(r.certFile, r.keyFile)
	if err != nil {
		return err
	}
	st, _ := os.Stat(r.certFile)
	r.mu.Lock()
	r.cert = &c
	if st != nil {
		r.modTime = st.ModTime()
	}
	r.lastCheck = time.Now()
	r.mu.Unlock()
	return nil
}

// GetCertificate implements tls.Config.GetCertificate.
func (r *CertReloader) GetCertificate(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	r.mu.RLock()
	c, last, mod := r.cert, r.lastCheck, r.modTime
	r.mu.RUnlock()
	if time.Since(last) <= time.Minute {
		return c, nil
	}

	// A busy TLS listener can invoke GetCertificate concurrently for many
	// handshakes. Serialize the once-per-minute filesystem check and re-read
	// the timestamp after taking the lock, otherwise every handshake in that
	// minute can call Stat and LoadX509KeyPair at the same time.
	r.checkMu.Lock()
	defer r.checkMu.Unlock()
	r.mu.RLock()
	c, last, mod = r.cert, r.lastCheck, r.modTime
	r.mu.RUnlock()
	if time.Since(last) <= time.Minute {
		return c, nil
	}
	r.mu.Lock()
	r.lastCheck = time.Now()
	r.mu.Unlock()
	if st, err := os.Stat(r.certFile); err == nil && st.ModTime().After(mod) {
		if err := r.reload(); err == nil {
			log.Printf("[cert] Reloaded renewed certificate %s", r.certFile)
			r.mu.RLock()
			c = r.cert
			r.mu.RUnlock()
		}
	}
	return c, nil
}

// NotAfter returns the expiry of the current leaf certificate.
func (r *CertReloader) NotAfter() time.Time {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.cert == nil || len(r.cert.Certificate) == 0 {
		return time.Time{}
	}
	leaf, err := x509.ParseCertificate(r.cert.Certificate[0])
	if err != nil {
		return time.Time{}
	}
	return leaf.NotAfter
}
