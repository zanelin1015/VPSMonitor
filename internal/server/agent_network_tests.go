package server

import (
	"context"
	"log"
	"net/http"
	"net/netip"
	"time"

	"bridge-core/internal/model"
	"bridge-core/internal/networktest"
)

type networkTestView struct {
	Target string                  `json:"target"`
	Run    *model.AgentNetworkTest `json:"run,omitempty"`
}

func (a *App) handleAgentNetworkTest(w http.ResponseWriter, r *http.Request, agentID string) {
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
	snapshot, _ := a.store.GetLatest(agentID)
	target := agentNetworkTestTarget(agent, snapshot.Summary)

	switch r.Method {
	case http.MethodGet:
		if current, running := a.networkTestJobs.Load(agentID); running {
			writeJSON(w, http.StatusOK, networkTestView{target, current.(*model.AgentNetworkTest)})
			return
		}
		run, err := a.store.GetAgentNetworkTest(agentID, "route")
		if err != nil {
			writeError(w, http.StatusInternalServerError, "读取测试结果失败")
			return
		}
		if run != nil && run.Target != target {
			run = nil
		}
		if run != nil {
			for i := range run.Results {
				classifyNetworkTestPath(&run.Results[i])
			}
		}
		writeJSON(w, http.StatusOK, networkTestView{target, run})
	case http.MethodPost:
		if target == "" {
			writeError(w, http.StatusBadRequest, "请先在 Client 连接中配置公网入口")
			return
		}
		run := &model.AgentNetworkTest{Target: target, StartedAt: time.Now().UTC(), IncludeReturn: true}
		if current, loaded := a.networkTestJobs.LoadOrStore(agentID, run); loaded {
			writeJSON(w, http.StatusAccepted, networkTestView{target, current.(*model.AgentNetworkTest)})
			return
		}
		actor := model.XUIActionActor{Role: user.Role, AccountID: user.ID, Username: user.Username}
		go a.runAgentNetworkTest(agentID, actor, snapshot.OS, *run)
		writeJSON(w, http.StatusAccepted, networkTestView{target, run})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func agentNetworkTestTarget(agent model.AgentRecord, summary model.VPSSummary) string {
	entry := agent.Config.Entry
	if entry.Connection.PublicAccess == "none" {
		return ""
	}
	if host := normalizeNetworkTestHost(entry.Connection.PublicAddress); host != "" {
		return host
	}
	var mappedHost string
	for _, mapping := range entry.Mappings {
		if !mapping.UseForExport || mapping.ExportScope() != model.EntryScopePublic || !mapping.DefaultExport {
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

func normalizeNetworkTestHost(value string) string { return networktest.NormalizeHost(value) }

func networkTestPublicIP(ip netip.Addr) bool { return networktest.PublicIP(ip) }

func (a *App) runAgentNetworkTest(agentID string, actor model.XUIActionActor, osName string, run model.AgentNetworkTest) {
	defer a.networkTestJobs.Delete(agentID)
	ctx, cancel := context.WithTimeout(context.Background(), 115*time.Second)
	defer cancel()
	forward := make(chan []model.AgentNetworkTestPath, 1)
	back := make(chan []model.AgentNetworkTestPath, 1)
	go func() { forward <- networktest.RunGlobalping(ctx, networkTestHTTP, "route", run.Target) }()
	go func() { back <- a.runAgentNetworkReturn(ctx, agentID, actor, osName) }()
	run.Results = append(<-forward, (<-back)...)
	enrichNetworkTestRoutes(ctx, run.Results)
	completedAt := time.Now().UTC()
	run.CompletedAt = &completedAt
	if err := a.store.SaveAgentNetworkTest(agentID, "route", run); err != nil {
		log.Printf("save Client network test for %s: %v", agentID, err)
	}
}
