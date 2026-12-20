package netns

import (
	"fmt"
	"strings"
)

// Ruleset returns the nftables policy applied inside the rootless pasta
// network namespace. It blocks host/namespace ports, RFC1918 LAN ranges,
// link-local addresses, and Tailscale ranges while allowing public internet
// egress with source NAT.
func Ruleset(tapIface, guestIP, uplinkExpr string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "table inet vmx_filter {\n")
	fmt.Fprintf(&b, "  chain input {\n")
	fmt.Fprintf(&b, "    type filter hook input priority 0; policy accept;\n")
	fmt.Fprintf(&b, "    iifname %q drop\n", tapIface)
	fmt.Fprintf(&b, "  }\n")
	fmt.Fprintf(&b, "  chain forward {\n")
	fmt.Fprintf(&b, "    type filter hook forward priority 0; policy drop;\n")
	fmt.Fprintf(&b, "    ct state established,related accept\n")
	fmt.Fprintf(&b, "    iifname %q meta nfproto ipv6 drop\n", tapIface)
	fmt.Fprintf(&b, "    iifname %q ip daddr { 0.0.0.0/8, 10.0.0.0/8, 100.64.0.0/10, 127.0.0.0/8, 169.254.0.0/16, 172.16.0.0/12, 192.168.0.0/16, 198.18.0.0/15, 224.0.0.0/4, 240.0.0.0/4 } drop\n", tapIface)
	fmt.Fprintf(&b, "    iifname %q oifname %q accept\n", tapIface, uplinkExpr)
	fmt.Fprintf(&b, "  }\n")
	fmt.Fprintf(&b, "}\n")
	fmt.Fprintf(&b, "table ip vmx_nat {\n")
	fmt.Fprintf(&b, "  chain postrouting {\n")
	fmt.Fprintf(&b, "    type nat hook postrouting priority 100;\n")
	fmt.Fprintf(&b, "    ip saddr %s/32 oifname %q masquerade\n", guestIP, uplinkExpr)
	fmt.Fprintf(&b, "  }\n")
	fmt.Fprintf(&b, "}\n")
	return b.String()
}
