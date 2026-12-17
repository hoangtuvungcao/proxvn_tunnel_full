package shield

import (
	"strings"
	"testing"
)

func testConfig() Config {
	n, a := DefaultLimits()
	return Config{Enabled: true, Mode: ModeNormal,
		PublicTCP: []PortRange{{443, 443}, {10000, 20000}}, ClientPort: 8882,
		UDP: []PortRange{{8882, 8882}, {10000, 20000}}, Exclude: []int{18787},
		Normal: n, Attack: a, Exempt443: []string{"173.245.48.0/20", "2400:cb00::/32"}}
}

func TestRenderExcludesOtherServices(t *testing.T) {
	c := testConfig()
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	out := c.Render()
	for _, want := range []string{
		"elements = { 443, 10000-18786, 18788-20000 }",
		"elements = { 8882, 10000-18786, 18788-20000 }",
		"limit rate over 60/second burst 120 packets",
		"tcp dport 8882 ct state new add @csyn4 { ip saddr limit rate over 500/second burst 1000 packets }",
		"tcp dport 443 ip saddr @exempt4 return",
		"delete table inet proxvn_shield",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	for _, bad := range []string{"dport 22", "dport 80 ", "3000", "18787 "} {
		if strings.Contains(out, bad) {
			t.Errorf("rendered rules touch another service (%q)", bad)
		}
	}
}

func TestAttackModeUsesAttackLimits(t *testing.T) {
	c := testConfig()
	c.Mode = ModeAttack
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(c.Render(), "limit rate over 20/second burst 40 packets") {
		t.Fatal("attack limits not rendered")
	}
}

func TestValidateRejects(t *testing.T) {
	cases := map[string]func(*Config){
		"mode":       func(c *Config) { c.Mode = "panic" },
		"range":      func(c *Config) { c.PublicTCP = []PortRange{{20, 10}} },
		"port":       func(c *Config) { c.UDP = []PortRange{{1, 70000}} },
		"limit":      func(c *Config) { c.Normal.SynRate = 0 },
		"burst":      func(c *Config) { c.Attack.SynBurst = 1 },
		"allow":      func(c *Config) { c.Allow = []string{"1.2.3.4; flush ruleset"} },
		"nothing":    func(c *Config) { c.PublicTCP, c.UDP, c.ClientPort = nil, nil, 0 },
		"exclude":    func(c *Config) { c.Exclude = []int{0} },
		"clientport": func(c *Config) { c.ClientPort = 99999 },
	}
	for name, mutate := range cases {
		c := testConfig()
		mutate(&c)
		if err := c.Validate(); err == nil {
			t.Errorf("%s: invalid config accepted", name)
		}
	}
}

func TestParsePrefixNormalises(t *testing.T) {
	for in, want := range map[string]string{
		"203.0.113.9":        "203.0.113.9/32",
		"::ffff:203.0.113.9": "203.0.113.9/32",
		"203.0.113.9/24":     "203.0.113.0/24",
		"2001:db8::1/64":     "2001:db8::/64",
	} {
		p, err := ParsePrefix(in)
		if err != nil || p.String() != want {
			t.Errorf("%s -> %v %v, want %s", in, p, err, want)
		}
	}
	if _, err := ParsePrefix("203.0.113.9 } ; flush ruleset"); err == nil {
		t.Error("garbage accepted")
	}
}

func TestMergeAndSubtract(t *testing.T) {
	got := joinRanges(merge(subtract([]PortRange{{10, 20}, {15, 30}, {31, 31}}, []int{10, 20, 31})))
	if got != "11-19, 21-30" {
		t.Fatalf("got %q", got)
	}
}
