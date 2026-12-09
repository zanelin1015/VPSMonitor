package networktest

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"time"

	"bridge-core/internal/model"
)

type Carrier struct {
	Name             string
	ASNs             []int
	Cities           []string
	ReturnTarget     string
	ReturnTargetIPv6 string
}

var Carriers = []Carrier{
	{"telecom", []int{4134, 4811, 4812, 58466, 141679}, []string{"Shanghai", "Guangzhou"}, "ipv4.sha-4134.endpoint.nxtrace.org", "ipv6.sha-4134.endpoint.nxtrace.org"},
	{"unicom", []int{4837, 17621, 17622, 17623, 4808, 17816}, []string{"Shanghai", "Wuhan"}, "ipv4.sha-4837.endpoint.nxtrace.org", "ipv6.sha-4837.endpoint.nxtrace.org"},
	{"mobile", []int{9808, 56040, 56041, 56045, 56046, 56048, 24445}, []string{"Guangzhou", "Wuhan"}, "ipv4.can-9808.endpoint.nxtrace.org", "ipv6.can-9808.endpoint.nxtrace.org"},
}

func NormalizeHost(value string) string {
	value = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(value), "."))
	if ip, err := netip.ParseAddr(strings.Trim(value, "[]")); err == nil {
		if PublicIP(ip) {
			return ip.Unmap().String()
		}
		return ""
	}
	if !strings.Contains(value, ".") || !model.ValidEntryHost(value) {
		return ""
	}
	return value
}

var reservedNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001:db8::/32"),
}

func PublicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" {
		return false
	}
	for _, prefix := range reservedNetworks {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

func ResolveIP(ctx context.Context, target, family string) (netip.Addr, error) {
	if ip, err := netip.ParseAddr(target); err == nil {
		ip = ip.Unmap()
		if PublicIP(ip) && (family == "" || family == "ip4" && ip.Is4() || family == "ip6" && ip.Is6()) {
			return ip, nil
		}
		return netip.Addr{}, fmt.Errorf("没有可用的公网 IP")
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	for _, network := range []string{"ip4", "ip6"} {
		if family != "" && network != family {
			continue
		}
		ips, _ := net.DefaultResolver.LookupNetIP(ctx, network, target)
		for _, ip := range ips {
			ip = ip.Unmap()
			if PublicIP(ip) && (network == "ip4" && ip.Is4() || network == "ip6" && ip.Is6()) {
				return ip, nil
			}
		}
	}
	return netip.Addr{}, fmt.Errorf("没有解析到有效的公网 IP")
}

func Rows(direction string, carriers ...Carrier) []model.AgentNetworkTestPath {
	if len(carriers) == 0 {
		carriers = Carriers
	}
	rows := make([]model.AgentNetworkTestPath, len(carriers))
	for i, carrier := range carriers {
		rows[i] = model.AgentNetworkTestPath{Carrier: carrier.Name, Direction: direction}
	}
	return rows
}

func RowsError(rows []model.AgentNetworkTestPath, message string) []model.AgentNetworkTestPath {
	for i := range rows {
		if rows[i].Error == "" {
			rows[i].Error = message
		}
	}
	return rows
}
