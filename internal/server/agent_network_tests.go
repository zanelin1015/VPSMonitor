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
	Target       string                  `json:"target"`
	Unavailable  string                  `json:"unavailable,omitempty"`
	Run          *model.AgentNetworkTest `json:"run,omitempty"`
	CanRetry     bool                    `json:"can_retry"`
	Retrying     bool                    `json:"retrying"`
	RetryBlocked string                  `json:"retry_blocked,omitempty"`
}

func (a *App) handleAgentNetworkTest(w http.ResponseWriter, r *http.Request, agentID string) {
	user, _, ok := a.requireRootAdmin(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	ipVersion := 4
	switch r.URL.Query().Get("family") {
	case "", "ipv4":
	case "ipv6":
		ipVersion = 6
	default:
		writeError(w, http.StatusBadRequest, "无效的 IP 版本")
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
	run, err := a.store.GetAgentNetworkTest(agentID, model.AgentRouteTestKind(ipVersion))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取测试结果失败")
		return
	}
	if run != nil {
		prepareSavedRoutePaths(run)
	}
	plan := planAgentRouteRetry(run)
	view := networkTestView{Run: run}
	canReturn := true
	if ipVersion == 6 {
		view.Target, canReturn = agentIPv6RouteEndpoints(r.Context(), agent, snapshot.Summary)
		switch {
		case run == nil && view.Target == "" && !canReturn:
			view.Unavailable = "当前未发现公网 IPv6 入口或 Client 公网 IPv6 地址"
		case run != nil && run.Target == "":
			view.Unavailable = "首检时未发现公网 IPv6 入口，仅检测回程"
		case run != nil && !run.IncludeReturn:
			view.Unavailable = "首检时未发现 Client 公网 IPv6 地址，仅检测去程"
		}
	} else {
		view.Target = agentNetworkTestTarget(agent, snapshot.Summary)
	}
	now := time.Now().UTC()
	view.Retrying = run != nil && run.RetryStartedAt != nil && now.Sub(*run.RetryStartedAt) < agentRouteCheckTimeout+time.Minute
	if !view.Retrying && agent.Config.AllowsRouteRetry() && (len(plan.forward) > 0 || len(plan.back) > 0) {
		switch {
		case len(plan.forward) > 0 && view.Target == "":
			view.RetryBlocked = "当前缺少公网入口，无法重试"
		case (ipVersion == 4 || len(plan.forward) > 0) && view.Target != run.Target:
			view.RetryBlocked = "公网入口已变更，原检测记录无法按项重试"
		case len(plan.back) > 0 && !canReturn:
			view.RetryBlocked = "当前缺少 Client 公网 IPv6 地址，无法重试回程"
		case len(plan.back) > 0 && strings.TrimSpace(snapshot.OS) == "":
			view.RetryBlocked = "Client 尚未上报系统信息，无法重试回程"
		default:
			view.CanRetry = true
		}
	}
	if r.Method == http.MethodPost {
		a.startAgentRouteRetry(w, user, agent, snapshot.OS, view, plan, now)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func prepareSavedRoutePaths(run *model.AgentNetworkTest) {
	for i := range run.Results {
		path := &run.Results[i]
		if run.Outcome == "" && len(path.Hops) > 0 {
			classifyNetworkTestPath(path)
		}
		path.Lines = recognizedRouteLines(*path)
		path.Status = routePathStatus(*path)
	}
}

func routePathStatus(path model.AgentNetworkTestPath) string {
	switch {
	case path.Stats != nil && path.Stats.Loss >= 100, strings.HasPrefix(path.Error, "目标未响应"):
		return "unreachable"
	case path.Error != "":
		return "failed"
	default:
		return "completed"
	}
}

func routePathIssue(path model.AgentNetworkTestPath) string {
	switch {
	case path.Error != "":
		return path.Error
	case routePathStatus(path) == "unreachable":
		return "目标未响应"
	case len(recognizedRouteLines(path)) == 0:
		return "未识别线路类型"
	default:
		return ""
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
		for _, run := range runs[agent.AgentID] {
			prepareSavedRoutePaths(&run)
			for _, path := range run.Results {
				if (path.Direction == "forward" || path.Direction == "return") &&
					slices.ContainsFunc(networktest.Carriers, func(carrier networktest.Carrier) bool {
						return carrier.Name == path.Carrier
					}) {
					agent.RoutePaths = append(agent.RoutePaths, model.AgentRoutePathSummary{
						IPVersion: run.IPVersion, Carrier: path.Carrier, Direction: path.Direction, Lines: path.Lines, Status: path.Status,
					})
				}
			}
		}
	}
}

func agentNetworkTestTarget(agent model.AgentRecord, summary model.VPSSummary) string {
	connection := agent.Config.Entry.Connection
	if connection.PublicAccess == "none" {
		return ""
	}
	if target := agentConfiguredRouteTarget(agent.Config.Entry); target != "" {
		if ip, err := netip.ParseAddr(target); err == nil && ip.Is6() {
			return ""
		}
		return target
	}
	if model.EntryUsesPortMapping(connection) {
		return ""
	}
	for _, address := range []string{summary.PublicIPv4, agent.PublicIPv4, summary.ObservedIP} {
		if ip, err := netip.ParseAddr(address); err == nil && ip.Unmap().Is4() && networkTestPublicIP(ip) {
			return ip.Unmap().String()
		}
	}
	return ""
}

func agentIPv6RouteEndpoints(ctx context.Context, agent model.AgentRecord, summary model.VPSSummary) (target string, canReturn bool) {
	entry := agent.Config.Entry
	if entry.Connection.PublicAccess == "none" {
		return "", false
	}
	var clientIP string
	for _, address := range []string{summary.PublicIPv6, summary.ObservedIP, agent.PublicIPv6} {
		if ip, err := netip.ParseAddr(strings.Trim(strings.TrimSpace(address), "[]")); err == nil && ip.Unmap().Is6() && networkTestPublicIP(ip) {
			clientIP = ip.String()
			break
		}
	}
	mapped := model.EntryUsesPortMapping(entry.Connection)
	if host := agentConfiguredRouteTarget(entry); host != "" {
		if ip, err := networktest.ResolveIP(ctx, host, "ip6"); err == nil {
			return ip.String(), clientIP != "" || !mapped
		}
	}
	if mapped {
		return "", clientIP != ""
	}
	return clientIP, clientIP != ""
}

func agentConfiguredRouteTarget(entry model.AgentEntryConfig) string {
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
	return ""
}

func normalizeNetworkTestHost(value string) string { return networktest.NormalizeHost(value) }

func networkTestPublicIP(ip netip.Addr) bool { return networktest.PublicIP(ip) }

func (a *App) maybeStartAgentRouteCheck(cfg model.ManagedAgentConfig, snapshot model.AgentSnapshot) {
	if !cfg.NeedsRouteCheck() && !cfg.AllowsRouteRetry() {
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
		if err := a.checkAgentRouteVersion(snapshot, 6); err != nil {
			log.Printf("Client %s 处理 IPv6 线路首检记录失败：%v", snapshot.AgentID, err)
		}
	}()
}

func (a *App) checkAgentRoute(snapshot model.AgentSnapshot) error {
	return a.checkAgentRouteVersion(snapshot, 4)
}

func (a *App) checkAgentRouteVersion(snapshot model.AgentSnapshot, ipVersion int) error {
	agent, found, err := a.store.GetAgent(snapshot.AgentID)
	if err != nil || !found {
		return err
	}
	if (ipVersion == 6 && !agent.Config.AllowsRouteRetry()) || (ipVersion == 4 && !agent.Config.NeedsRouteCheck()) {
		return nil
	}
	run, err := a.store.GetAgentNetworkTest(agent.AgentID, model.AgentRouteTestKind(ipVersion))
	if err != nil {
		return err
	}
	if run != nil && (run.Outcome != "" || run.RetryStartedAt != nil ||
		(run.CompletedAt == nil && time.Since(run.StartedAt) < agentRouteCheckTimeout+time.Minute)) {
		return nil
	}
	target, canReturn := agentNetworkTestTarget(agent, snapshot.Summary), true
	if ipVersion == 6 {
		target, canReturn = agentIPv6RouteEndpoints(context.Background(), agent, snapshot.Summary)
	}
	if run == nil {
		if (target == "" && (ipVersion == 4 || !canReturn)) || strings.TrimSpace(snapshot.OS) == "" {
			return nil
		}
		probeTarget := target
		if ipVersion == 4 {
			ip, err := networktest.ResolveIP(context.Background(), target, "ip4")
			if err != nil {
				return nil
			}
			probeTarget = ip.String()
		}
		run = &model.AgentNetworkTest{IPVersion: ipVersion, Target: target, StartedAt: time.Now().UTC(), IncludeReturn: canReturn}
		claimed, err := a.store.ClaimAgentRouteCheck(agent.AgentID, *run)
		if err != nil || !claimed {
			return err
		}
		actor := model.XUIActionActor{Role: "system", Username: "route-check"}
		var plan routeCheckPlan
		if probeTarget != "" {
			plan.forward = networktest.Carriers
		}
		if canReturn {
			plan.back = networktest.Carriers
		}
		run.Results = a.measureAgentRoute(agent.AgentID, snapshot.OS, probeTarget, actor, ipVersion, plan)
		completedAt := time.Now().UTC()
		run.CompletedAt = &completedAt
	} else {
		if run.CompletedAt == nil {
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
	return a.finishAgentRouteCheck(agent, run)
}

func (a *App) finishAgentRouteCheck(agent model.AgentRecord, run *model.AgentNetworkTest) error {
	lines := summarizeAgentRouteCheck(run)
	reportResult, err := a.store.FinishAgentRouteCheck(agent.AgentID, *run, lines)
	if err != nil {
		return err
	}
	a.clearDashboardCache()
	if !reportResult {
		return nil
	}
	if len(lines) > 0 && run.IPVersion != 6 {
		a.clearCustomerOverviewCache()
	}
	if len(run.Issues) > 0 {
		stage, startedAt := "首检", run.StartedAt
		if run.RetryStartedAt != nil {
			stage, startedAt = "重试", *run.RetryStartedAt
		}
		key, family := ":route-check", ""
		if run.IPVersion == 6 {
			key, family = ":route-check-v6", " IPv6"
		}
		detail := strings.Join(run.Issues, "；")
		if run.Target != "" {
			detail = fmt.Sprintf("公网入口 %s。%s", run.Target, detail)
		}
		log.Printf("Client %s%s 线路%s %s：%s", agent.AgentID, family, stage, run.Outcome, detail)
		if a.alerts != nil {
			a.alerts.dispatch(alertMessage{
				key:         "agent:" + agent.AgentID + key,
				fingerprint: startedAt.Format(time.RFC3339Nano),
				title:       "Client" + family + " 线路" + stage + "未全部识别",
				severity:    "warning",
				detail:      detail,
				agent:       agent,
			}, deliverDailyAlerts)
		}
	}
	return nil
}

func (a *App) measureAgentRoute(agentID, osName, target string, actor model.XUIActionActor, ipVersion int, plan routeCheckPlan) []model.AgentNetworkTestPath {
	ctx, cancel := context.WithTimeout(context.Background(), agentRouteCheckTimeout)
	defer cancel()
	forward := make(chan []model.AgentNetworkTestPath, 1)
	back := make(chan []model.AgentNetworkTestPath, 1)
	go func() {
		defer close(forward)
		if len(plan.forward) > 0 {
			ip, err := networktest.ResolveIP(ctx, target, routeIPFamily(ipVersion))
			if err != nil {
				forward <- networktest.RowsError(networktest.Rows("forward", plan.forward...), err.Error())
				return
			}
			forward <- networktest.RunGlobalping(ctx, networkTestHTTP, "route", ip.String(), plan.forward...)
		}
	}()
	go func() {
		defer close(back)
		if len(plan.back) > 0 {
			back <- a.runAgentNetworkReturn(ctx, agentID, actor, osName, ipVersion, plan.back)
		}
	}()
	results := append(<-forward, (<-back)...)
	enrichNetworkTestRoutes(ctx, results)
	return results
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
		if issue := routePathIssue(path); issue != "" {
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
