package shield

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"time"
)

// DefaultSocket is where the helper listens. The directory is created by
// systemd (RuntimeDirectory=proxvn-shield) with group proxvn.
const DefaultSocket = "/run/proxvn-shield/shield.sock"

// MaxMessage bounds one request or response on the socket.
const MaxMessage = 1 << 20

// MaxBanBatch bounds the addresses in one ban request.
const MaxBanBatch = 4096

// Request is one operation. Exactly the fields of its Op are used.
type Request struct {
	Op     string   `json:"op"` // status | apply | ban | unban
	Config *Config  `json:"config,omitempty"`
	IPs    []string `json:"ips,omitempty"`
	TTL    int      `json:"ttl,omitempty"` // seconds, ban only
}

// Response answers a Request.
type Response struct {
	OK     bool    `json:"ok"`
	Error  string  `json:"error,omitempty"`
	Status *Status `json:"status,omitempty"`
}

// Status is what the helper reports back.
type Status struct {
	Enabled   bool             `json:"enabled"`
	Mode      string           `json:"mode"`
	Applied   bool             `json:"applied"`    // table present in the kernel
	AppliedAt int64            `json:"applied_at"` // unix seconds
	LastError string           `json:"last_error,omitempty"`
	Counters  map[string]Count `json:"counters"`  // by CounterNames
	Banned    int              `json:"banned"`    // elements in banned4 + banned6
	Tracking  int              `json:"tracking"`  // sources currently rate-tracked
	Conntrack int              `json:"conntrack"` // kernel connection-table entries
	ConnMax   int              `json:"conntrack_max"`
	SynCookie uint64           `json:"syncookies_sent"`
	Overflows uint64           `json:"listen_overflows"`
	Config    *Config          `json:"config,omitempty"`
}

// Count is one nftables counter.
type Count struct {
	Packets uint64 `json:"packets"`
	Bytes   uint64 `json:"bytes"`
}

// ValidBanTTL bounds kernel bans: one minute to thirty days.
func ValidBanTTL(sec int) bool { return sec >= 60 && sec <= 30*24*3600 }

// Client talks to the helper. The zero value uses DefaultSocket.
type Client struct {
	Socket  string
	Timeout time.Duration
}

// Do sends one request and waits for its response.
func (c *Client) Do(ctx context.Context, req Request) (*Response, error) {
	sock := c.Socket
	if sock == "" {
		sock = DefaultSocket
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", sock)
	if err != nil {
		return nil, fmt.Errorf("shield helper unavailable: %w", err)
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	if len(body) > MaxMessage {
		return nil, errors.New("request too large")
	}
	if _, err := conn.Write(append(body, '\n')); err != nil {
		return nil, err
	}
	r := bufio.NewReaderSize(conn, 64<<10)
	line, err := readLine(r, MaxMessage)
	if err != nil {
		return nil, err
	}
	var resp Response
	if err := json.Unmarshal(line, &resp); err != nil {
		return nil, err
	}
	if !resp.OK {
		return &resp, errors.New(resp.Error)
	}
	return &resp, nil
}

// readLine reads up to '\n' and refuses anything longer than max.
func readLine(r *bufio.Reader, max int) ([]byte, error) {
	var out []byte
	for {
		chunk, isPrefix, err := r.ReadLine()
		if err != nil {
			return nil, err
		}
		out = append(out, chunk...)
		if len(out) > max {
			return nil, errors.New("message too large")
		}
		if !isPrefix {
			return out, nil
		}
	}
}

// ReadLine is exported for the helper.
func ReadLine(r *bufio.Reader) ([]byte, error) { return readLine(r, MaxMessage) }
