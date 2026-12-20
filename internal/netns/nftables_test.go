package netns

import (
	"strings"
	"testing"
)

func TestRulesetBlocksPrivateLoopbackAndTailscale(t *testing.T) {
	got := Ruleset("vm0", "10.200.0.2", "eth0")

	mustContain := []string{
		`type filter hook forward priority 0; policy drop;`,
		`iifname "vm0" drop`,
		`iifname "vm0" meta nfproto ipv6 drop`,
		`0.0.0.0/8`,
		`10.0.0.0/8`,
		`172.16.0.0/12`,
		`192.168.0.0/16`,
		`169.254.0.0/16`,
		`100.64.0.0/10`,
		`127.0.0.0/8`,
		`198.18.0.0/15`,
		`224.0.0.0/4`,
		`240.0.0.0/4`,
		`iifname "vm0" oifname "eth0" accept`,
		`ip saddr 10.200.0.2/32 oifname "eth0" masquerade`,
	}
	for _, want := range mustContain {
		if !strings.Contains(got, want) {
			t.Errorf("ruleset missing %q:\n%s", want, got)
		}
	}
}
