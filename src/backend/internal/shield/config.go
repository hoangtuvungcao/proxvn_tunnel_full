// Package shield is the L4 anti-DDoS layer of ProxVN: an nftables table that
// drops banned sources and per-source floods on ProxVN's own ports before
// they reach the server process.
//
// The table is owned by a small privileged helper (cmd/shield). The tunnel
// server never gets CAP_NET_ADMIN: it talks to the helper over a unix socket
// with a handful of fixed operations, and every value is validated here, on
// both sides of that socket.
package shield

import (
	"errors"
	"fmt"
	"net/netip"
	"sort"
	"strconv"
	"strings"
)

// Table is the nftables table the helper owns. Disabling the shield deletes
// exactly this table and nothing else (UFW and other tables are untouched).
const Table = "proxvn_shield"

// Mode switches between everyday limits and tighter limits for an attack.
const (
	ModeNormal = "normal"
	ModeAttack = "attack"
)

// Limits are per source address (IPv4) or per /64 (IPv6).
type Limits struct {
	SynRate     int `json:"syn_rate"`     // new TCP connections per second, public ports
	SynBurst    int `json:"syn_burst"`    //
	ConnMax     int `json:"conn_max"`     // concurrent TCP connections, public ports
	ClientRate  int `json:"client_rate"`  // new TCP connections per second, client port
	ClientBurst int `json:"client_burst"` //
	ClientConns int `json:"client_conns"` // concurrent TCP connections, client port
	UDPRate     int `json:"udp_rate"`     // UDP packets per second, UDP ports
	UDPBurst    int `json:"udp_burst"`    //
}

// Config is everything the helper needs to render the table.
type Config struct {
	Enabled bool   `json:"enabled"`
	Mode    string `json:"mode"`

	// Ports. Public TCP ports get the strict limits; ClientPort carries the
	// tunnel clients' control and data connections (one TCP connection per
	// proxied visitor stream), so it gets its own, much higher, limits.
	PublicTCP  []PortRange `json:"public_tcp"`
	ClientPort int         `json:"client_port"`
	UDP        []PortRange `json:"udp"`
	Exclude    []int       `json:"exclude"` // never matched: other services' ports

	Normal Limits `json:"normal"`
	Attack Limits `json:"attack"`

	// Allow: sources never limited or banned (loopback is always added).
	Allow []string `json:"allow"`
	// Exempt443: sources that skip per-source limits on port 443 only
	// (a CDN that connects on behalf of many visitors).
	Exempt443 []string `json:"exempt_443"`
}

// PortRange is an inclusive range; a single port has From == To.
type PortRange struct {
	From int `json:"from"`
	To   int `json:"to"`
}

func (r PortRange) String() string {
	if r.From == r.To {
		return strconv.Itoa(r.From)
	}
	return fmt.Sprintf("%d-%d", r.From, r.To)
}

// DefaultLimits are tuned for one VPS that carries tunnels for many people:
// generous for real users, low enough that one source cannot fill the
// connection table.
func DefaultLimits() (normal, attack Limits) {
	normal = Limits{SynRate: 60, SynBurst: 120, ConnMax: 256, ClientRate: 500, ClientBurst: 1000, ClientConns: 4096, UDPRate: 5000, UDPBurst: 10000}
	attack = Limits{SynRate: 20, SynBurst: 40, ConnMax: 64, ClientRate: 300, ClientBurst: 600, ClientConns: 2048, UDPRate: 1500, UDPBurst: 3000}
	return
}

// Active returns the limits of the current mode.
func (c Config) Active() Limits {
	if c.Mode == ModeAttack {
		return c.Attack
	}
	return c.Normal
}

func (l Limits) validate(name string) error {
	check := func(field string, v, lo, hi int) error {
		if v < lo || v > hi {
			return fmt.Errorf("%s.%s must be between %d and %d", name, field, lo, hi)
		}
		return nil
	}
	for _, e := range []error{
		check("syn_rate", l.SynRate, 1, 100000), check("syn_burst", l.SynBurst, 1, 200000),
		check("conn_max", l.ConnMax, 4, 100000),
		check("client_rate", l.ClientRate, 1, 100000), check("client_burst", l.ClientBurst, 1, 200000),
		check("client_conns", l.ClientConns, 16, 1000000),
		check("udp_rate", l.UDPRate, 10, 10000000), check("udp_burst", l.UDPBurst, 10, 20000000),
	} {
		if e != nil {
			return e
		}
	}
	if l.SynBurst < l.SynRate || l.ClientBurst < l.ClientRate || l.UDPBurst < l.UDPRate {
		return fmt.Errorf("%s: a burst cannot be lower than its rate", name)
	}
	return nil
}

func validRanges(name string, rs []PortRange, max int) error {
	if len(rs) > max {
		return fmt.Errorf("too many %s ranges", name)
	}
	for _, r := range rs {
		if r.From < 1 || r.To > 65535 || r.From > r.To {
			return fmt.Errorf("invalid %s range %d-%d", name, r.From, r.To)
		}
	}
	return nil
}

// ParsePrefix accepts an address or a CIDR and returns the masked prefix.
func ParsePrefix(s string) (netip.Prefix, error) {
	s = strings.TrimSpace(s)
	if strings.Contains(s, "/") {
		p, err := netip.ParsePrefix(s)
		if err != nil {
			return netip.Prefix{}, err
		}
		p = netip.PrefixFrom(p.Addr().Unmap(), p.Bits()-unmapBits(p.Addr()))
		return p.Masked(), nil
	}
	a, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Prefix{}, err
	}
	a = a.Unmap()
	return netip.PrefixFrom(a, a.BitLen()), nil
}

func unmapBits(a netip.Addr) int {
	if a.Is4In6() {
		return 96
	}
	return 0
}

// Validate normalises the config in place and rejects anything that could
// produce a surprising rule.
func (c *Config) Validate() error {
	if c.Mode == "" {
		c.Mode = ModeNormal
	}
	if c.Mode != ModeNormal && c.Mode != ModeAttack {
		return errors.New("mode must be normal or attack")
	}
	if err := validRanges("public_tcp", c.PublicTCP, 32); err != nil {
		return err
	}
	if err := validRanges("udp", c.UDP, 32); err != nil {
		return err
	}
	if len(c.PublicTCP) == 0 && c.ClientPort == 0 && len(c.UDP) == 0 {
		return errors.New("no ports to protect")
	}
	if c.ClientPort < 0 || c.ClientPort > 65535 {
		return errors.New("invalid client_port")
	}
	if len(c.Exclude) > 64 {
		return errors.New("too many excluded ports")
	}
	for _, p := range c.Exclude {
		if p < 1 || p > 65535 {
			return fmt.Errorf("invalid excluded port %d", p)
		}
	}
	if err := c.Normal.validate("normal"); err != nil {
		return err
	}
	if err := c.Attack.validate("attack"); err != nil {
		return err
	}
	for _, list := range []*[]string{&c.Allow, &c.Exempt443} {
		if len(*list) > 512 {
			return errors.New("too many allow entries")
		}
		out := make([]string, 0, len(*list))
		for _, s := range *list {
			p, err := ParsePrefix(s)
			if err != nil {
				return fmt.Errorf("invalid address %q", s)
			}
			out = append(out, p.String())
		}
		*list = out
	}
	return nil
}

// subtract removes excluded ports from ranges.
func subtract(rs []PortRange, exclude []int) []PortRange {
	ex := append([]int(nil), exclude...)
	sort.Ints(ex)
	var out []PortRange
	for _, r := range rs {
		cur := r
		for _, p := range ex {
			if p < cur.From || p > cur.To {
				continue
			}
			if p > cur.From {
				out = append(out, PortRange{cur.From, p - 1})
			}
			cur.From = p + 1
			if cur.From > cur.To {
				break
			}
		}
		if cur.From <= cur.To {
			out = append(out, cur)
		}
	}
	return out
}

// merge sorts ranges and joins overlapping or adjacent ones (nftables
// rejects overlapping interval elements).
func merge(rs []PortRange) []PortRange {
	if len(rs) == 0 {
		return nil
	}
	s := append([]PortRange(nil), rs...)
	sort.Slice(s, func(i, j int) bool { return s[i].From < s[j].From })
	out := []PortRange{s[0]}
	for _, r := range s[1:] {
		last := &out[len(out)-1]
		if r.From <= last.To+1 {
			if r.To > last.To {
				last.To = r.To
			}
			continue
		}
		out = append(out, r)
	}
	return out
}

func joinRanges(rs []PortRange) string {
	parts := make([]string, len(rs))
	for i, r := range rs {
		parts[i] = r.String()
	}
	return strings.Join(parts, ", ")
}

func splitFamilies(list []string) (v4, v6 []string) {
	for _, s := range list {
		p, err := ParsePrefix(s)
		if err != nil {
			continue
		}
		if p.Addr().Is4() {
			v4 = append(v4, p.String())
		} else {
			v6 = append(v6, p.String())
		}
	}
	return
}

// mergePrefixes drops prefixes contained in another one (nftables refuses
// overlapping interval elements).
func mergePrefixes(list []string) []string {
	ps := make([]netip.Prefix, 0, len(list))
	for _, s := range list {
		if p, err := netip.ParsePrefix(s); err == nil {
			ps = append(ps, p)
		}
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i].Bits() < ps[j].Bits() })
	var keep []netip.Prefix
next:
	for _, p := range ps {
		for _, k := range keep {
			if k.Overlaps(p) {
				continue next
			}
		}
		keep = append(keep, p)
	}
	out := make([]string, len(keep))
	for i, p := range keep {
		out[i] = p.String()
	}
	sort.Strings(out)
	return out
}

func elements(list []string) string {
	if len(list) == 0 {
		return ""
	}
	return " elements = { " + strings.Join(list, ", ") + " };"
}

// Render returns the nft script that atomically replaces the table. The
// script is applied with `nft -f -`; the first two lines make it idempotent
// (create if missing, then delete) so the whole replacement is one
// transaction.
func (c Config) Render() string {
	l := c.Active()
	pub := merge(subtract(c.PublicTCP, c.Exclude))
	udp := merge(subtract(c.UDP, c.Exclude))
	client := 0
	if c.ClientPort > 0 && !contains(c.Exclude, c.ClientPort) {
		client = c.ClientPort
	}
	allow4, allow6 := splitFamilies(append([]string{"127.0.0.0/8", "::1/128"}, c.Allow...))
	ex4, ex6 := splitFamilies(c.Exempt443)
	allow4, allow6, ex4, ex6 = mergePrefixes(allow4), mergePrefixes(allow6), mergePrefixes(ex4), mergePrefixes(ex6)
	has443 := false
	for _, r := range pub {
		if r.From <= 443 && 443 <= r.To {
			has443 = true
		}
	}

	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	w("table inet %s", Table)
	w("delete table inet %s", Table)
	w("table inet %s {", Table)
	w("\tset allow4 { type ipv4_addr; flags interval;%s }", elements(allow4))
	w("\tset allow6 { type ipv6_addr; flags interval;%s }", elements(allow6))
	w("\tset exempt4 { type ipv4_addr; flags interval;%s }", elements(ex4))
	w("\tset exempt6 { type ipv6_addr; flags interval;%s }", elements(ex6))
	w("\tset banned4 { type ipv4_addr; flags interval, timeout; size 262144; }")
	w("\tset banned6 { type ipv6_addr; flags interval, timeout; size 262144; }")
	if len(pub) > 0 {
		w("\tset tports { type inet_service; flags interval; elements = { %s }; }", joinRanges(pub))
	}
	if len(udp) > 0 {
		w("\tset uports { type inet_service; flags interval; elements = { %s }; }", joinRanges(udp))
	}
	for _, s := range []string{"syn4", "csyn4", "udp4"} {
		w("\tset %s { type ipv4_addr; flags dynamic, timeout; timeout 60s; size 262144; }", s)
	}
	for _, s := range []string{"syn6", "csyn6", "udp6"} {
		w("\tset %s { type ipv6_addr; flags dynamic, timeout; timeout 60s; size 262144; }", s)
	}
	w("\tset conn4 { type ipv4_addr; flags dynamic; size 262144; }")
	w("\tset conn6 { type ipv6_addr; flags dynamic; size 262144; }")
	w("\tset cconn4 { type ipv4_addr; flags dynamic; size 262144; }")
	w("\tset cconn6 { type ipv6_addr; flags dynamic; size 262144; }")
	for _, n := range CounterNames {
		w("\tcounter %s { }", n)
	}

	// prerouting/raw: before conntrack, so banned and malformed traffic
	// never creates connection-tracking state.
	w("\tchain pre {")
	w("\t\ttype filter hook prerouting priority raw; policy accept;")
	w("\t\tip saddr @allow4 return")
	w("\t\tip6 saddr @allow6 return")
	if len(pub) > 0 {
		w("\t\ttcp dport @tports ip saddr @banned4 counter name banned drop")
		w("\t\ttcp dport @tports ip6 saddr @banned6 counter name banned drop")
	}
	if client > 0 {
		w("\t\ttcp dport %d ip saddr @banned4 counter name banned drop", client)
		w("\t\ttcp dport %d ip6 saddr @banned6 counter name banned drop", client)
	}
	if len(udp) > 0 {
		w("\t\tudp dport @uports ip saddr @banned4 counter name banned drop")
		w("\t\tudp dport @uports ip6 saddr @banned6 counter name banned drop")
	}
	var tcpPorts []string
	if len(pub) > 0 {
		tcpPorts = append(tcpPorts, "@tports")
	}
	if client > 0 {
		tcpPorts = append(tcpPorts, strconv.Itoa(client))
	}
	for _, tp := range tcpPorts {
		w("\t\ttcp dport %s tcp flags & (fin|syn) == (fin|syn) counter name malformed drop", tp)
		w("\t\ttcp dport %s tcp flags & (syn|rst) == (syn|rst) counter name malformed drop", tp)
		w("\t\ttcp dport %s tcp flags & (fin|syn|rst|psh|ack|urg) == 0x0 counter name malformed drop", tp)
		w("\t\ttcp dport %s tcp flags & (fin|psh|urg) == (fin|psh|urg) counter name malformed drop", tp)
		w("\t\ttcp dport %s tcp flags & (fin|syn|rst|ack) == syn tcp option maxseg size 1-535 counter name malformed drop", tp)
	}
	w("\t}")

	// input: per-source limits on new connections and UDP packets.
	w("\tchain in {")
	w("\t\ttype filter hook input priority filter - 10; policy accept;")
	w("\t\tip saddr @allow4 return")
	w("\t\tip6 saddr @allow6 return")
	if has443 {
		w("\t\ttcp dport 443 ip saddr @exempt4 return")
		w("\t\ttcp dport 443 ip6 saddr @exempt6 return")
	}
	if len(pub) > 0 {
		w("\t\ttcp dport @tports ct state new add @syn4 { ip saddr limit rate over %d/second burst %d packets } counter name syn_flood drop", l.SynRate, l.SynBurst)
		w("\t\ttcp dport @tports ct state new add @syn6 { ip6 saddr and ffff:ffff:ffff:ffff:: limit rate over %d/second burst %d packets } counter name syn_flood drop", l.SynRate, l.SynBurst)
		w("\t\ttcp dport @tports ct state new add @conn4 { ip saddr ct count over %d } counter name conn_limit reject with tcp reset", l.ConnMax)
		w("\t\ttcp dport @tports ct state new add @conn6 { ip6 saddr ct count over %d } counter name conn_limit reject with tcp reset", l.ConnMax)
	}
	if client > 0 {
		w("\t\ttcp dport %d ct state new add @csyn4 { ip saddr limit rate over %d/second burst %d packets } counter name syn_flood drop", client, l.ClientRate, l.ClientBurst)
		w("\t\ttcp dport %d ct state new add @csyn6 { ip6 saddr and ffff:ffff:ffff:ffff:: limit rate over %d/second burst %d packets } counter name syn_flood drop", client, l.ClientRate, l.ClientBurst)
		w("\t\ttcp dport %d ct state new add @cconn4 { ip saddr ct count over %d } counter name conn_limit reject with tcp reset", client, l.ClientConns)
		w("\t\ttcp dport %d ct state new add @cconn6 { ip6 saddr ct count over %d } counter name conn_limit reject with tcp reset", client, l.ClientConns)
	}
	if len(udp) > 0 {
		w("\t\tudp dport @uports add @udp4 { ip saddr limit rate over %d/second burst %d packets } counter name udp_flood drop", l.UDPRate, l.UDPBurst)
		w("\t\tudp dport @uports add @udp6 { ip6 saddr and ffff:ffff:ffff:ffff:: limit rate over %d/second burst %d packets } counter name udp_flood drop", l.UDPRate, l.UDPBurst)
	}
	w("\t}")
	w("}")
	return b.String()
}

// CounterNames are the named counters the status reports, one per reason.
var CounterNames = []string{"banned", "malformed", "syn_flood", "conn_limit", "udp_flood"}

func contains(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
