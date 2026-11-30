package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"bridge-core/internal/model"
	"bridge-core/internal/networktest"
)

func TestAgentPingMonitorPersistsHeartbeatHistory(t *testing.T) {
	f := newCustomerOwnerFixture(t)
	const agentID = "ping-client"
	registered, err := testRegisterAgent(f.s, model.AgentRegisterRequest{AgentID: agentID})
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/agents/" + agentID
	remoteAddr := "8.8.8.8:12345"
	call := func(token, agentToken, method, endpoint string, body any, status int) *httptest.ResponseRecorder {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(method, path+endpoint, bytes.NewReader(raw))
		r.RemoteAddr = remoteAddr
		if token != "" {
			r.AddCookie(&http.Cookie{Name: adminSessionCookieName, Value: token})
		}
		if agentToken != "" {
			r.Header.Set("X-Agent-Token", agentToken)
		}
		w := httptest.NewRecorder()
		f.app.Handler().ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: got %d, want %d, body %s", method, endpoint, w.Code, status, w.Body.String())
		}
		return w
	}
	const endpoint = "/ping-monitor"
	call(f.area, "", http.MethodGet, endpoint, nil, http.StatusForbidden)
	call(f.root, "", http.MethodPut, endpoint, nil, http.StatusMethodNotAllowed)

	avg := 24.7
	results := networktest.Rows("forward")
	results[0].City, results[0].SourceASN = "Shanghai", 4134
	results[0].Target = "8.8.8.8"
	results[0].Stats = &model.AgentNetworkStats{AverageMS: &avg, Loss: 20}
	results[1].Error = "探针不可用"
	results[2].City, results[2].SourceASN = "Guangzhou", 9808
	results[2].Target = "8.8.8.8"
	results[2].Stats = &model.AgentNetworkStats{Loss: 100}
	at := time.Now().UTC().Truncate(time.Minute).Add(-2 * time.Minute)
	report := model.AgentSnapshot{AgentID: agentID, PingSamples: []model.AgentPingSample{
		{CollectedAt: at, Target: "8.8.8.8", Results: results},
		{CollectedAt: at.Add(3 * time.Second), Target: "8.8.8.8", Results: results},
		{CollectedAt: at.Add(time.Minute), Target: "8.8.8.8", Results: results},
		{CollectedAt: at.Add(10 * time.Minute), Target: "8.8.8.8", Results: results},
	}}
	call("", "wrong-token", http.MethodPost, "/heartbeat", report, http.StatusUnauthorized)
	reply := call("", registered.AgentToken, http.MethodPost, "/heartbeat", report, http.StatusOK)
	var heartbeat model.AgentHeartbeatResponse
	if err := json.Unmarshal(reply.Body.Bytes(), &heartbeat); err != nil || heartbeat.PingMonitorIP != "8.8.8.8" {
		t.Fatalf("heartbeat did not return Client IP: %#v, %v", heartbeat, err)
	}
	call("", registered.AgentToken, http.MethodPost, "/heartbeat", report, http.StatusOK)
	remoteAddr = "1.1.1.1:12345"
	reply = call("", registered.AgentToken, http.MethodPost, "/heartbeat", model.AgentSnapshot{AgentID: agentID}, http.StatusOK)
	if err := json.Unmarshal(reply.Body.Bytes(), &heartbeat); err != nil || heartbeat.PingMonitorIP != "1.1.1.1" {
		t.Fatalf("heartbeat kept the previous Client IP: %#v, %v", heartbeat, err)
	}
	var history struct {
		Target  string                  `json:"target"`
		IXRelay bool                    `json:"ix_relay"`
		Samples []model.AgentPingSample `json:"samples"`
	}
	reply = call(f.root, "", http.MethodGet, endpoint+"?range=1h", nil, http.StatusOK)
	if err := json.Unmarshal(reply.Body.Bytes(), &history); err != nil || len(history.Samples) != 2 || history.Target != "1.1.1.1" {
		t.Fatalf("wrong number of saved samples: %#v, %v", history, err)
	}
	first := history.Samples[0]
	if !first.CollectedAt.Equal(at) || first.Target != "8.8.8.8" || first.Results[0].Target != "8.8.8.8" ||
		first.Results[0].Stats.AverageMS == nil || *first.Results[0].Stats.AverageMS != avg ||
		first.Results[1].Stats != nil || first.Results[1].Error == "" ||
		first.Results[2].Stats.Loss != 100 || first.Results[2].Stats.AverageMS != nil {
		t.Fatalf("wrong saved ping results: %#v", first)
	}
	latest, found := f.s.GetLatest(agentID)
	if !found || len(latest.PingSamples) != 0 {
		t.Fatal("ping history should be stored separately from the latest heartbeat")
	}

	purposes := []string{model.AgentPurposeIXRelay}
	if err := f.s.UpdateAgentClassifications([]string{agentID}, model.AgentClassificationPatch{Purposes: &purposes}, "test"); err != nil {
		t.Fatal(err)
	}
	checkIX := func(t *testing.T) {
		t.Helper()
		report.PingSamples = []model.AgentPingSample{{CollectedAt: at.Add(-time.Minute), Target: "8.8.8.8", Results: results}}
		reply := call("", registered.AgentToken, http.MethodPost, "/heartbeat", report, http.StatusOK)
		var heartbeat model.AgentHeartbeatResponse
		if err := json.Unmarshal(reply.Body.Bytes(), &heartbeat); err != nil || heartbeat.PingMonitorIP != "" {
			t.Fatalf("IX Client received a probing target: %#v, %v", heartbeat, err)
		}
		reply = call(f.root, "", http.MethodGet, endpoint+"?range=1h", nil, http.StatusOK)
		if err := json.Unmarshal(reply.Body.Bytes(), &history); err != nil || !history.IXRelay || history.Target != "" || len(history.Samples) != 2 {
			t.Fatalf("IX Client should keep previously saved history without storing new samples: %#v, %v", history, err)
		}
	}
	t.Run("classified IX relay", checkIX)
	t.Run("IX only connection", func(t *testing.T) {
		purposes := []string{}
		if err := f.s.UpdateAgentClassifications([]string{agentID}, model.AgentClassificationPatch{Purposes: &purposes}, "test"); err != nil {
			t.Fatal(err)
		}
		cfg := model.ManagedAgentConfig{Entry: model.AgentEntryConfig{Connection: model.EntryConnectionConfig{PublicAccess: "none", IXEnabled: true}}}
		if _, err := testUpdateAgentConfig(f.s, agentID, cfg); err != nil {
			t.Fatal(err)
		}
		checkIX(t)
	})
}

func TestAgentPingMonitorIPChoosesPublicAddress(t *testing.T) {
	app := &App{trustedProxies: []netip.Prefix{netip.MustParsePrefix("9.9.9.0/24")}}
	cases := []struct {
		name    string
		summary model.VPSSummary
		want    string
	}{
		{"observed IPv4", model.VPSSummary{ServerSeenIP: "::ffff:8.8.4.4", PublicIPv4: "8.8.8.8"}, "8.8.4.4"},
		{"reported IPv4 beats IPv6", model.VPSSummary{ServerSeenIP: "2606:4700:4700::1111", PublicIPv4: "8.8.8.8"}, "8.8.8.8"},
		{"IPv6 fallback", model.VPSSummary{ServerSeenIP: "100.64.1.23", PublicIPv6: "2606:4700:4700::1111"}, "2606:4700:4700::1111"},
		{"trusted proxy is not the target", model.VPSSummary{ServerSeenIP: "9.9.9.9", PublicIPv4: "8.8.8.8"}, "8.8.8.8"},
		{"no public IP", model.VPSSummary{ServerSeenIP: "192.168.1.5", PublicIPv4: "example.net", PublicIPv6: "fe80::1"}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := app.agentPingMonitorIP(tc.summary); got != tc.want {
				t.Fatalf("target = %q, want %q", got, tc.want)
			}
		})
	}
}
