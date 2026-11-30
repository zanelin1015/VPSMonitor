package server

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"

	"bridge-core/internal/model"
	"bridge-core/internal/networktest"
)

const agentRouteCheckTimeout = 115 * time.Second

type networkTestView struct {
	Target string                  `json:"target"`
	Run    *model.AgentNetworkTest `json:"run,omitempty"`
}

func (a *App) handleAgentNetworkTest(w http.ResponseWriter, r *http.Request, agentID string) {
	_, _, ok := a.requireRootAdmin(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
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
	run, err := a.store.GetAgentNetworkTest(agentID, "route")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取测试结果失败")
		return
	}
	if run != nil {
		prepareSavedRoutePaths(run)
	}
	writeJSON(w, http.StatusOK, networkTestView{agentNetworkTestTarget(agent, snapshot.Summary), run})
}

func prepareSavedRoutePaths(run *model.AgentNetworkTest) {
	for i := range run.Results {
		path := &run.Results[i]
		if run.Outcome == "" && len(path.Hops) > 0 {
			classifyNetworkTestPath(path)
		}
		path.Lines = recognizedRouteLines(*path)
		switch {
		case path.Stats != nil && path.Stats.Loss >= 100, strings.HasPrefix(path.Error, "目标未响应"):
			path.Status = "unreachable"
		case path.Error != "":
			path.Status = "failed"
		default:
			path.Status = "completed"
		}
	}
}

func recognizedRouteLines(path model.AgentNetworkTestPath) []string {
	if path.RouteType != "standard" && path.RouteType != "optimized" {
		return nil
	}
	var lines []string
	for _, line := range path.Lines {
		if line != "" && line != "联通国际 10099" && !slices.Contains(lines, line) {
			lines = append(lines, line)
		}
	}
	return lines
}

func (a *App) populateDashboardRouteChecks(user model.AdminUser, view *model.GlobalDashboardView) {
	if !isRootAdmin(user) || len(view.Agents) == 0 {
		return
	}
	runs, err := a.store.ListCompletedAgentRouteChecks()
	if err != nil {
		log.Printf("load Client route checks for dashboard: %v", err)
		return
	}
	for i := range view.Agents {
		agent := &view.Agents[i]
		run, ok := runs[agent.AgentID]
		if !ok {
			continue
		}
		prepareSavedRoutePaths(&run)
		for _, path := range run.Results {
			if (path.Direction == "forward" || path.Direction == "return") &&
				slices.ContainsFunc(networktest.Carriers, func(carrier networktest.Carrier) bool {
					return carrier.Name == path.Carrier
				}) {
				agent.RoutePaths = append(agent.RoutePaths, model.AgentRoutePathSummary{
					Carrier: path.Carrier, Direction: path.Direction, Lines: path.Lines, Status: path.Status,
				})
			}
		}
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

func (a *App) maybeStartAgentRouteCheck(cfg model.ManagedAgentConfig, snapshot model.AgentSnapshot) {
	if !cfg.NeedsRouteCheck() {
		return
	}
	select {
	case a.routeCheckSlots <- struct{}{}:
	default:
		return
	}
	go func() {
		defer func() { <-a.routeCheckSlots }()
		if err := a.checkAgentRoute(snapshot); err != nil {
			log.Printf("Client %s 处理线路首检记录失败：%v", snapshot.AgentID, err)
		}
	}()
}

func (a *App) checkAgentRoute(snapshot model.AgentSnapshot) error {
	agent, found, err := a.store.GetAgent(snapshot.AgentID)
	if err != nil || !found {
		return err
	}
	if !agent.Config.NeedsRouteCheck() {
		return nil
	}
	run, err := a.store.GetAgentNetworkTest(agent.AgentID, "route")
	if err != nil {
		return err
	}
	target := agentNetworkTestTarget(agent, snapshot.Summary)
	if run == nil {
		if target == "" || strings.TrimSpace(snapshot.OS) == "" {
			return nil
		}
		run = &model.AgentNetworkTest{Target: target, StartedAt: time.Now().UTC(), IncludeReturn: true}
		claimed, err := a.store.ClaimAgentRouteCheck(agent.AgentID, *run)
		if err != nil || !claimed {
			return err
		}
		a.measureAgentRoute(agent.AgentID, snapshot.OS, run)
	} else {
		if run.Outcome != "" {
			return nil
		}
		if run.CompletedAt == nil {
			if time.Since(run.StartedAt) < agentRouteCheckTimeout+time.Minute {
				return nil
			}
			now := time.Now().UTC()
			run.CompletedAt = &now
			run.Issues = []string{"首检中断，未取得检测结果"}
		} else if target != "" && run.Target != target {
			run.Issues = []string{"现有检测记录对应旧公网入口"}
		} else {
			for i := range run.Results {
				classifyNetworkTestPath(&run.Results[i])
			}
		}
	}
	lines := summarizeAgentRouteCheck(run)
	reportResult, err := a.store.FinishAgentRouteCheck(agent.AgentID, *run, lines)
	if err != nil {
		return err
	}
	a.clearDashboardCache()
	if !reportResult {
		return nil
	}
	if len(lines) > 0 {
		a.clearCustomerOverviewCache()
	}
	if len(run.Issues) > 0 {
		detail := fmt.Sprintf("公网入口 %s。%s", run.Target, strings.Join(run.Issues, "；"))
		log.Printf("Client %s 线路首检 %s：%s", agent.AgentID, run.Outcome, detail)
		if a.alerts != nil {
			a.alerts.dispatch(alertMessage{
				key:         "agent:" + agent.AgentID + ":route-check",
				fingerprint: run.StartedAt.Format(time.RFC3339Nano),
				title:       "Client 线路首检未全部识别",
				severity:    "warning",
				detail:      detail,
				agent:       agent,
			}, deliverDailyAlerts)
		}
	}
	return nil
}

func (a *App) measureAgentRoute(agentID, osName string, run *model.AgentNetworkTest) {
	ctx, cancel := context.WithTimeout(context.Background(), agentRouteCheckTimeout)
	defer cancel()
	forward := make(chan []model.AgentNetworkTestPath, 1)
	back := make(chan []model.AgentNetworkTestPath, 1)
	actor := model.XUIActionActor{Role: "system", Username: "route-check"}
	go func() { forward <- networktest.RunGlobalping(ctx, networkTestHTTP, "route", run.Target) }()
	go func() { back <- a.runAgentNetworkReturn(ctx, agentID, actor, osName) }()
	run.Results = append(<-forward, (<-back)...)
	enrichNetworkTestRoutes(ctx, run.Results)
	completedAt := time.Now().UTC()
	run.CompletedAt = &completedAt
}

func summarizeAgentRouteCheck(run *model.AgentNetworkTest) []string {
	if len(run.Issues) > 0 {
		run.Outcome = "failed"
		return nil
	}
	var lines []string
	if len(run.Results) == 0 {
		run.Issues = []string{"未取得检测结果"}
	}
	carrierNames := map[string]string{"telecom": "电信", "unicom": "联通", "mobile": "移动"}
	for _, path := range run.Results {
		recognized := recognizedRouteLines(path)
		for _, line := range recognized {
			if !slices.Contains(lines, line) {
				lines = append(lines, line)
			}
		}
		issue := path.Error
		if issue == "" && path.Stats != nil && path.Stats.Loss == 100 {
			issue = "目标未响应"
		}
		if issue == "" && len(recognized) == 0 {
			issue = "未识别线路类型"
		}
		if issue != "" {
			direction := "去程"
			if path.Direction == "return" {
				direction = "回程"
			}
			run.Issues = append(run.Issues, carrierNames[path.Carrier]+direction+"："+issue)
		}
	}
	switch {
	case len(lines) == 0:
		run.Outcome = "failed"
	case len(run.Issues) > 0:
		run.Outcome = "partial"
	default:
		run.Outcome = "recognized"
	}
	return lines
}
