package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"bridge-core/internal/model"
)

type networkTestCarrier struct {
	name         string
	asns         []int
	cities       []string
	returnTarget string
}

var networkTestCarriers = []networkTestCarrier{
	{"telecom", []int{4134, 4811, 4812, 58466, 141679}, []string{"Shanghai", "Guangzhou"}, "ipv4.sha-4134.endpoint.nxtrace.org"},
	{"unicom", []int{4837, 17621, 17622, 17623, 4808, 17816}, []string{"Shanghai", "Wuhan"}, "ipv4.sha-4837.endpoint.nxtrace.org"},
	{"mobile", []int{9808, 56040, 56041, 56045, 56046, 56048, 24445}, []string{"Guangzhou", "Wuhan"}, "ipv4.can-9808.endpoint.nxtrace.org"},
}

type networkTestKey struct {
	agentID string
	kind    string
}

type networkTestView struct {
	Target string                  `json:"target"`
	Run    *model.AgentNetworkTest `json:"run,omitempty"`
}

func (a *App) handleAgentNetworkTest(w http.ResponseWriter, r *http.Request, agentID, kind string) {
	user, _, ok := a.requireRootAdmin(w, r)
	if !ok {
		return
	}
	agent, found, err := a.store.GetAgent(agentID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取 Client 失败")
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "Client 不存在")
		return
	}
	key := networkTestKey{agentID, kind}
	snapshot, _ := a.store.GetLatest(agentID)
	target := agentNetworkTestTarget(agent, snapshot.Summary)

	switch r.Method {
	case http.MethodGet:
		if current, running := a.networkTestJobs.Load(key); running {
			writeJSON(w, http.StatusOK, networkTestView{target, current.(*model.AgentNetworkTest)})
			return
		}
		run, err := a.store.GetAgentNetworkTest(agentID, kind)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "读取测试结果失败")
			return
		}
		if run != nil && run.Target != target {
			run = nil
		}
		writeJSON(w, http.StatusOK, networkTestView{target, run})
	case http.MethodPost:
		if target == "" {
			writeError(w, http.StatusBadRequest, "请先在 Client 连接中配置公网入口")
			return
		}
		var request struct {
			IncludeReturn bool `json:"include_return"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			writeError(w, http.StatusBadRequest, "无效的测试参数")
			return
		}
		run := &model.AgentNetworkTest{Target: target, StartedAt: time.Now().UTC(), IncludeReturn: kind == "route" || request.IncludeReturn}
		if current, loaded := a.networkTestJobs.LoadOrStore(key, run); loaded {
			writeJSON(w, http.StatusAccepted, networkTestView{target, current.(*model.AgentNetworkTest)})
			return
		}
		actor := model.XUIActionActor{Role: user.Role, AccountID: user.ID, Username: user.Username}
		go a.runAgentNetworkTest(key, actor, snapshot.OS, *run)
		writeJSON(w, http.StatusAccepted, networkTestView{target, run})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func agentNetworkTestTarget(agent model.AgentRecord, summary model.VPSSummary) string {
	entry := agent.Config.Entry
	if host := normalizeNetworkTestHost(entry.Connection.PublicAddress); host != "" {
		return host
	}
	var mappedHost string
	for _, mapping := range entry.Mappings {
		if !mapping.UseForExport || !mapping.DefaultExport {
			continue
		}
		host := normalizeNetworkTestHost(mapping.Address)
		if host == "" {
			continue
		}
		if mappedHost != "" && mappedHost != host {
			mappedHost = ""
			break
		}
		mappedHost = host
	}
	for _, address := range append([]string{mappedHost, entry.ImportDomain}, entry.Addresses...) {
		if host := normalizeNetworkTestHost(address); host != "" {
			return host
		}
	}
	if model.EntryUsesPortMapping(entry.Connection) {
		return ""
	}
	for _, address := range []string{summary.PublicIPv4, agent.PublicIPv4, summary.ObservedIP, summary.PublicIPv6, agent.PublicIPv6} {
		if ip, err := netip.ParseAddr(address); err == nil && networkTestPublicIP(ip) {
			return ip.Unmap().String()
		}
	}
	return ""
}

func normalizeNetworkTestHost(value string) string {
	value = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(value), "."))
	if ip, err := netip.ParseAddr(strings.Trim(value, "[]")); err == nil {
		if networkTestPublicIP(ip) {
			return ip.Unmap().String()
		}
		return ""
	}
	if !strings.Contains(value, ".") || !model.ValidEntryHost(value) {
		return ""
	}
	return value
}

var networkTestReserved = []netip.Prefix{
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

func networkTestPublicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" {
		return false
	}
	for _, prefix := range networkTestReserved {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

func resolveNetworkTestIP(ctx context.Context, target, family string) (netip.Addr, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	for _, network := range []string{"ip4", "ip6"} {
		if family != "" && network != family {
			continue
		}
		ips, _ := net.DefaultResolver.LookupNetIP(ctx, network, target)
		for _, ip := range ips {
			if networkTestPublicIP(ip) {
				return ip.Unmap(), nil
			}
		}
	}
	return netip.Addr{}, fmt.Errorf("没有解析到有效的公网 IP")
}

func networkTestRows(direction string) []model.AgentNetworkTestPath {
	rows := make([]model.AgentNetworkTestPath, len(networkTestCarriers))
	for i, carrier := range networkTestCarriers {
		rows[i] = model.AgentNetworkTestPath{Carrier: carrier.name, Direction: direction}
	}
	return rows
}

func networkTestRowsError(rows []model.AgentNetworkTestPath, message string) []model.AgentNetworkTestPath {
	for i := range rows {
		if rows[i].Error == "" {
			rows[i].Error = message
		}
	}
	return rows
}

func (a *App) runAgentNetworkTest(key networkTestKey, actor model.XUIActionActor, osName string, run model.AgentNetworkTest) {
	defer a.networkTestJobs.Delete(key)
	ctx, cancel := context.WithTimeout(context.Background(), 115*time.Second)
	defer cancel()
	forward := make(chan []model.AgentNetworkTestPath, 1)
	go func() { forward <- runGlobalpingNetworkTest(ctx, key.kind, run.Target) }()
	var back chan []model.AgentNetworkTestPath
	if run.IncludeReturn {
		back = make(chan []model.AgentNetworkTestPath, 1)
		go func() { back <- a.runAgentNetworkReturn(ctx, key, actor, osName) }()
	}
	run.Results = <-forward
	if back != nil {
		run.Results = append(run.Results, (<-back)...)
	}
	if key.kind == "route" {
		enrichNetworkTestRoutes(ctx, run.Results)
	}
	completedAt := time.Now().UTC()
	run.CompletedAt = &completedAt
	if err := a.store.SaveAgentNetworkTest(key.agentID, key.kind, run); err != nil {
		log.Printf("save Client network test for %s: %v", key.agentID, err)
	}
}
