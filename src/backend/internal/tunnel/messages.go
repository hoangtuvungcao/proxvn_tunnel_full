package tunnel

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// Version 9 requires owner-authenticated proxy callbacks and authenticated UDP
// routing/control packets. These wire changes require matching peer majors.
const Version = "9.1.3"

var (
	ErrIncompatibleVersion = errors.New("incompatible tunnel protocol")
	peerVersionPattern     = regexp.MustCompile(`^([0-9]+)\.[0-9]+\.[0-9]+(?:[-+][0-9A-Za-z.+-]+)?$`)
)

// ValidatePeerVersion allows compatible minor/patch releases but never silently
// treats an unversioned or older peer as supporting the current wire protocol.
// A version is a compatibility signal, not a substitute for authentication.
func ValidatePeerVersion(peerVersion string) error {
	peerVersion = strings.TrimSpace(peerVersion)
	major, _, _ := strings.Cut(Version, ".")
	if len(peerVersion) <= 128 {
		match := peerVersionPattern.FindStringSubmatch(peerVersion)
		if len(match) > 1 && match[1] == major {
			return nil
		}
	}
	return fmt.Errorf("%w: peer %.64q, local %s; update both ProxVN client and server to matching %s.x releases, then reconnect", ErrIncompatibleVersion, peerVersion, Version, major)
}

const (
	// MaxControlMessageBytes bounds the encoded control message received from
	// unauthenticated peers. Current TCP/UDP/HTTP controls have no inline body.
	MaxControlMessageBytes = 1 << 20
	// MaxLegacyControlMessageBytes also accommodates a legacy 32 MiB HTTP body
	// after base64 encoding. Use this larger budget only for trusted servers.
	MaxLegacyControlMessageBytes = 48 << 20
)

var ErrControlMessageTooLarge = errors.New("control message exceeds size limit")

// ControlReader limits bytes read during one JSON Decode operation, including
// whitespace and unknown fields. Reset must be called immediately before each
// Decode, under the same lock used to serialize decoding. It must wrap the
// existing buffered connection reader so any raw proxy bytes remain available.
//
// A json.Decoder may retain lookahead from the preceding message. Consequently
// its effective per-message limit can be up to twice the configured budget,
// while its total buffered input remains bounded. ControlReader is not safe for
// concurrent use without external synchronization.
type ControlReader struct {
	reader    io.Reader
	limit     int
	remaining int
}

func NewControlReader(reader io.Reader, limit int) *ControlReader {
	if limit <= 0 {
		limit = MaxControlMessageBytes
	}
	if limit > MaxLegacyControlMessageBytes {
		limit = MaxLegacyControlMessageBytes
	}
	return &ControlReader{reader: reader, limit: limit, remaining: limit}
}

func (r *ControlReader) Reset() {
	r.remaining = r.limit
}

func (r *ControlReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if r.remaining <= 0 {
		return 0, ErrControlMessageTooLarge
	}
	if len(p) > r.remaining {
		p = p[:r.remaining]
	}
	n, err := r.reader.Read(p)
	r.remaining -= n
	return n, err
}

// Message is the control-plane payload exchanged between tunnel peers.
type Message struct {
	Type          string `json:"type"`
	Key           string `json:"key,omitempty"`
	ClientID      string `json:"client_id,omitempty"`
	RemotePort    int    `json:"remote_port,omitempty"`
	RequestedPort int    `json:"requested_port,omitempty"` // Port client wants to reuse on reconnect
	Generation    int64  `json:"generation,omitempty"`     // Generation number to prevent ghost sessions
	Target        string `json:"target,omitempty"`
	ID            string `json:"id,omitempty"`
	Error         string `json:"error,omitempty"`
	Version       string `json:"version,omitempty"`
	Protocol      string `json:"protocol,omitempty"`
	RemoteAddr    string `json:"remote_addr,omitempty"`
	Payload       string `json:"payload,omitempty"`

	// HTTP tunneling fields
	Subdomain  string            `json:"subdomain,omitempty"`
	Method     string            `json:"method,omitempty"`
	Path       string            `json:"path,omitempty"`
	Headers    map[string]string `json:"headers,omitempty"`
	Body       []byte            `json:"body,omitempty"`
	StatusCode int               `json:"status_code,omitempty"`

	// Security
	UDPSecret  string `json:"udp_secret,omitempty"`  // Base64 encoded AES key
	BaseDomain string `json:"base_domain,omitempty"` // Base domain for HTTP tunnels
	PublicHost string `json:"public_host,omitempty"` // Host advertised for public TCP/UDP listeners
	Token      string `json:"token,omitempty"`       // Optional account API key (proxvn login)
	Account    string `json:"account,omitempty"`     // Username bound to the session (server → client)
}

// NewEncoder returns a JSON encoder with HTML escaping disabled.
func NewEncoder(w io.Writer) *json.Encoder {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc
}

// NewDecoder wraps the reader in a JSON decoder.
func NewDecoder(r io.Reader) *json.Decoder {
	return json.NewDecoder(r)
}

// GenerateID returns a random 16-byte hex string suitable for request IDs.
func GenerateID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
