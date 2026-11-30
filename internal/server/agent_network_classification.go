package server

import (
	"context"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"time"

	"bridge-core/internal/model"
)

// APNIC registers this interface range as AS10099 even when RIPE RIS
// has no route for the hop IP. See https://rdap.apnic.net/ip/162.219.85.6.
var unicomInternationalInterfaces = netip.MustParsePrefix("162.219.85.0/24")

// APNIC registers this range as the China Telecom CN2 backbone (CN2-BB).
// RIPE RIS may have no route for these interface addresses.
// See https://rdap.apnic.net/ip/59.43.189.37.
var telecomCN2Interfaces = netip.MustParsePrefix("59.43.0.0/16")

func networkTestRegisteredInterfaceASN(ip netip.Addr) int {
	switch {
	case telecomCN2Interfaces.Contains(ip):
		return 4809
	case unicomInternationalInterfaces.Contains(ip):
		return 10099
	default:
		return 0
	}
}

func enrichNetworkTestRoutes(ctx context.Context, paths []model.AgentNetworkTestPath) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	missing := make(map[netip.Addr][]*model.AgentNetworkTestHop)
	for i := range paths {
		path := &paths[i]
		for j := range path.Hops {
			hop := &path.Hops[j]
			ip, err := netip.ParseAddr(hop.IP)
			if err != nil || !networkTestPublicIP(ip) || ip.String() == path.Target || hop.ASN > 0 {
				continue
			}
			ip = ip.Unmap()
			if asn := networkTestRegisteredInterfaceASN(ip); asn > 0 {
				hop.ASN = asn
				continue
			}
			missing[ip] = append(missing[ip], hop)
		}
	}
	var workers sync.WaitGroup
	addresses := make(chan netip.Addr)
	for range min(10, len(missing)) {
		workers.Go(func() {
			for ip := range addresses {
				asn := lookupNetworkTestASN(ctx, ip)
				for _, hop := range missing[ip] {
					hop.ASN = asn
				}
			}
		})
	}
	for ip := range missing {
		select {
		case addresses <- ip:
		case <-ctx.Done():
		}
	}
	close(addresses)
	workers.Wait()
	for i := range paths {
		if paths[i].Error == "" && !slices.ContainsFunc(paths[i].Hops, func(hop model.AgentNetworkTestHop) bool { return hop.IP != "" }) {
			paths[i].Error = "未取得路由跳点"
		}
		classifyNetworkTestPath(&paths[i])
	}
}

func lookupNetworkTestASN(ctx context.Context, ip netip.Addr) int {
	var reply struct {
		Data struct {
			ASNs []string `json:"asns"`
		} `json:"data"`
	}
	endpoint := "https://stat.ripe.net/data/network-info/data.json?resource=" + url.QueryEscape(ip.String())
	if err := requestNetworkTestJSON(ctx, http.MethodGet, endpoint, nil, &reply); err != nil || len(reply.Data.ASNs) != 1 {
		return 0
	}
	asn, _ := strconv.Atoi(reply.Data.ASNs[0])
	return max(asn, 0)
}

func classifyNetworkTestPath(path *model.AgentNetworkTestPath) {
	path.RouteType = "unknown"
	path.Lines = nil
	hopsByASN := make(map[int]int)
	seenIPs := make(map[netip.Addr]bool, len(path.Hops))
	reached, incomplete := false, false
	for i := range path.Hops {
		hop := &path.Hops[i]
		addr, err := netip.ParseAddr(hop.IP)
		if err != nil {
			incomplete = true
			continue
		}
		addr = addr.Unmap()
		if addr.String() == path.Target {
			reached = true
			break
		}
		if !networkTestPublicIP(addr) {
			continue
		}
		if hop.ASN <= 0 {
			hop.ASN = networkTestRegisteredInterfaceASN(addr)
		}
		if hop.ASN <= 0 {
			incomplete = true
			continue
		}
		if !seenIPs[addr] {
			seenIPs[addr] = true
			hopsByASN[hop.ASN]++
		}
	}
	if hopsByASN[4809] > 0 {
		path.Lines = append(path.Lines, "CN2")
		path.RouteType = "optimized"
	}
	if hopsByASN[9929] > 0 {
		line := "9929"
		if hopsByASN[10099] > 0 {
			line = "9929/10099"
		}
		path.Lines = append(path.Lines, line)
		path.RouteType = "optimized"
	} else if hopsByASN[10099] > 0 {
		path.Lines = append(path.Lines, "联通国际 10099")
	}
	if hopsByASN[58807] > 0 {
		path.Lines = append(path.Lines, "CMIN2")
		path.RouteType = "optimized"
	}
	if len(path.Lines) > 0 || !reached || len(hopsByASN) < 2 {
		return
	}
	for _, standard := range []struct {
		asn  int
		line string
	}{{4134, "电信 163"}, {4837, "联通 169"}, {58453, "移动 CMI"}} {
		// A complete path needs one carrier hop. Gaps require corroboration
		// from a second distinct address on the same carrier.
		if hopsByASN[standard.asn] >= 2 || !incomplete && hopsByASN[standard.asn] == 1 {
			path.Lines = append(path.Lines, standard.line)
			path.RouteType = "standard"
		}
	}
}
