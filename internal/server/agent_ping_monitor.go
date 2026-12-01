package server

import (
	"encoding/json"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"bridge-core/internal/model"
	"bridge-core/internal/networktest"
)

func (a *App) handleAgentPingMonitor(w http.ResponseWriter, r *http.Request, agentID string) {
	if r.Method != http.MethodGet && r.Method != http.MethodPut {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if _, _, ok := a.requireRootAdmin(w, r); !ok {
		return
	}
	if r.Method == http.MethodPut {
		var req struct {
			Enabled *bool `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Enabled == nil {
			writeError(w, http.StatusBadRequest, "请选择是否开启网络监控")
			return
		}
		found, err := a.store.SetAgentPingMonitorEnabled(agentID, *req.Enabled)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "保存网络监控设置失败")
			return
		}
		if !found {
			writeError(w, http.StatusNotFound, "Client 不存在")
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"enabled": *req.Enabled})
		return
	}
	cfg, found, err := a.store.GetAgentConfig(agentID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取 Client 配置失败")
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "Client 不存在")
		return
	}

	end := time.Now().UTC().Truncate(time.Minute).Add(time.Minute)
	var start time.Time
	query := r.URL.Query()
	if date := query.Get("date"); date != "" {
		beijing := time.FixedZone("CST", 8*60*60)
		day, err := time.ParseInLocation(time.DateOnly, date, beijing)
		if err != nil {
			writeError(w, http.StatusBadRequest, "请选择有效的历史日期")
			return
		}
		start, end = day.UTC(), day.AddDate(0, 0, 1).UTC()
	} else {
		period := 24 * time.Hour
		switch query.Get("range") {
		case "1h":
			period = time.Hour
		case "", "24h":
		case "7d":
			period = 7 * 24 * time.Hour
		default:
			writeError(w, http.StatusBadRequest, "无效的 Ping 历史查询范围")
			return
		}
		start = end.Add(-period)
	}

	samples, err := a.store.ListAgentPingSamples(agentID, start, end)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取 Ping 历史失败")
		return
	}
	snapshot, _ := a.store.GetLatest(agentID)
	enabled, err := a.store.AgentPingMonitorEnabled(agentID, cfg.DefaultPingMonitorEnabled())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取网络监控设置失败")
		return
	}
	target := ""
	if enabled {
		target = a.agentPingMonitorIP(snapshot.Summary)
	}
	writeJSON(w, http.StatusOK, struct {
		Target  string                  `json:"target"`
		Enabled bool                    `json:"enabled"`
		From    time.Time               `json:"from"`
		To      time.Time               `json:"to"`
		Samples []model.AgentPingSample `json:"samples"`
	}{target, enabled, start, end, samples})
}

func (a *App) agentPingMonitorIP(summary model.VPSSummary) string {
	observed := summary.ServerSeenIP
	if observed == "" {
		observed = summary.ObservedIP
	}
	if a.isTrustedProxy(observed) {
		observed = ""
	}
	ipv6 := ""
	for _, address := range []string{observed, summary.PublicIPv4, summary.PublicIPv6} {
		ip, err := netip.ParseAddr(strings.TrimSpace(address))
		if err != nil || !networktest.PublicIP(ip) {
			continue
		}
		ip = ip.Unmap()
		if ip.Is4() {
			return ip.String()
		}
		if ipv6 == "" {
			ipv6 = ip.String()
		}
	}
	return ipv6
}

func validAgentPingSamples(samples []model.AgentPingSample, now time.Time) []model.AgentPingSample {
	if len(samples) > model.MaxAgentPingSamples {
		samples = samples[len(samples)-model.MaxAgentPingSamples:]
	}
	earliest, latest := now.Add(-2*time.Hour), now.Add(2*time.Minute)
	valid := samples[:0]
	for _, sample := range samples {
		ip, err := netip.ParseAddr(sample.Target)
		if sample.CollectedAt.Before(earliest) || sample.CollectedAt.After(latest) ||
			err != nil || !networktest.PublicIP(ip) ||
			len(sample.Results) != len(networktest.Carriers) {
			continue
		}
		complete := true
		for index, result := range sample.Results {
			if result.Carrier != networktest.Carriers[index].Name || !validPingResult(result, sample.Target) {
				complete = false
				break
			}
		}
		if complete {
			valid = append(valid, sample)
		}
	}
	return valid
}

func validPingResult(result model.AgentNetworkTestPath, target string) bool {
	if result.Direction != "forward" || len(result.City) > 96 || len(result.Error) > 512 ||
		len(result.Hops) != 0 || len(result.Lines) != 0 || result.RouteType != "" {
		return false
	}
	if result.Target != "" && result.Target != target {
		return false
	}
	if result.Stats == nil {
		return result.Error != ""
	}
	stats := result.Stats
	return result.Target != "" && result.City != "" && result.SourceASN > 0 &&
		stats.Loss >= 0 && stats.Loss <= 100 && (stats.AverageMS == nil || *stats.AverageMS >= 0)
}
