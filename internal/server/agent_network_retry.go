package server

import (
	"log"
	"net/http"
	"slices"
	"time"

	"bridge-core/internal/model"
	"bridge-core/internal/networktest"
)

type routeCheckPlan struct {
	forward []networktest.Carrier
	back    []networktest.Carrier
}

func planAgentRouteRetry(run *model.AgentNetworkTest) routeCheckPlan {
	if run == nil || run.CompletedAt == nil {
		return routeCheckPlan{}
	}
	if len(run.Results) == 0 {
		var plan routeCheckPlan
		if run.Target != "" || run.IPVersion != 6 {
			plan.forward = networktest.Carriers
		}
		if run.IncludeReturn {
			plan.back = networktest.Carriers
		}
		return plan
	}
	var plan routeCheckPlan
	for _, carrier := range networktest.Carriers {
		for _, path := range run.Results {
			if path.Carrier != carrier.Name || routePathIssue(path) == "" {
				continue
			}
			switch path.Direction {
			case "forward":
				plan.forward = append(plan.forward, carrier)
			case "return":
				plan.back = append(plan.back, carrier)
			}
		}
	}
	return plan
}

func (a *App) startAgentRouteRetry(w http.ResponseWriter, user model.AdminUser, agent model.AgentRecord, osName string, view networkTestView, plan routeCheckPlan, now time.Time) {
	if view.Retrying {
		writeError(w, http.StatusConflict, "该 Client 的线路重试正在进行")
		return
	}
	if !view.CanRetry {
		writeError(w, http.StatusConflict, firstNonEmptyString(view.RetryBlocked, "当前 Client 没有可重试的线路结果"))
		return
	}
	select {
	case a.routeCheckSlots <- struct{}{}:
	default:
		writeError(w, http.StatusServiceUnavailable, "线路检测任务繁忙，请稍后重试")
		return
	}
	run := view.Run
	claimed, err := a.store.ClaimAgentRouteRetry(agent.AgentID, *run, now)
	if err != nil || !claimed {
		<-a.routeCheckSlots
		if err != nil {
			log.Printf("claim Client route retry for %s: %v", agent.AgentID, err)
			writeError(w, http.StatusInternalServerError, "保存线路重试状态失败")
		} else {
			writeError(w, http.StatusConflict, "线路结果已更新，请刷新后重试")
		}
		return
	}
	run.RetryStartedAt = &now
	view.CanRetry = false
	view.Retrying = true
	writeJSON(w, http.StatusAccepted, view)
	go func() {
		defer func() { <-a.routeCheckSlots }()
		actor := model.XUIActionActor{Role: user.Role, AccountID: user.ID, Username: user.Username}
		results := a.measureAgentRoute(agent.AgentID, osName, run.Target, actor, run.IPVersion, plan)
		run.Results, run.LastRetry = mergeRetriedRoutePaths(run.Results, results)
		run.Issues = nil
		completedAt := time.Now().UTC()
		run.CompletedAt = &completedAt
		if err := a.finishAgentRouteCheck(agent, run); err != nil {
			log.Printf("finish Client route retry for %s: %v", agent.AgentID, err)
		}
	}()
}

func mergeRetriedRoutePaths(previous, retried []model.AgentNetworkTestPath) ([]model.AgentNetworkTestPath, *model.AgentNetworkRetry) {
	attempt := &model.AgentNetworkRetry{Checked: len(retried)}
	for _, path := range retried {
		index := slices.IndexFunc(previous, func(old model.AgentNetworkTestPath) bool {
			return old.Carrier == path.Carrier && old.Direction == path.Direction
		})
		issue := routePathIssue(path)
		keepPrevious := index >= 0 && len(recognizedRouteLines(previous[index])) > 0 && len(recognizedRouteLines(path)) == 0
		if issue != "" {
			attempt.Failures = append(attempt.Failures, model.AgentNetworkRetryFailure{
				Carrier: path.Carrier, Direction: path.Direction, Reason: issue, KeptPreviousLine: keepPrevious,
			})
		}
		if index < 0 {
			previous = append(previous, path)
			continue
		}
		if keepPrevious {
			previous[index].Error = issue
			continue
		}
		previous[index] = path
	}
	return previous, attempt
}
