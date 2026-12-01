package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"bridge-core/internal/config"
	"bridge-core/internal/model"
)

func TestPingMonitorUsesServerTargetForIXAndStopsWhenCleared(t *testing.T) {
	const agentID = "ping"
	responses := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/agents/ping/heartbeat":
			_ = json.NewEncoder(w).Encode(model.AgentHeartbeatResponse{Status: "accepted", PingMonitorIP: <-responses})
		case "/api/v1/agents/ping/xui/actions":
			_, _ = w.Write([]byte("[]"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	app, err := New(config.ClientConfig{AgentID: agentID, AgentToken: "fixture", ServerURL: server.URL, RequestTimeoutSeconds: 3})
	if err != nil {
		t.Fatal(err)
	}
	cfg := model.ManagedAgentConfig{AgentID: agentID}
	run := func(ip, want string) {
		t.Helper()
		responses <- ip
		if err := app.runOnceWithConfig(context.Background(), cfg); err != nil {
			t.Fatal(err)
		}
		if app.pingMonitor.target != want {
			t.Fatalf("target = %q, want %q", app.pingMonitor.target, want)
		}
	}
	run("8.8.8.8", "8.8.8.8")
	run("2606:4700:4700::1111", "2606:4700:4700::1111")
	run("192.168.1.3", "")
	run("ping.example.net", "")
	run("1.1.1.1", "1.1.1.1")
	cfg.Entry.Classification = &model.AgentClassification{Purposes: []string{model.AgentPurposeIXRelay}}
	run("8.8.8.8", "8.8.8.8")
	run("", "")
}

func TestPingMonitorAcknowledgesOnlySentSamples(t *testing.T) {
	var monitor pingMonitor
	at := time.Now()
	monitor.add(model.AgentPingSample{CollectedAt: at})
	sent := monitor.pendingSamples()
	next := at.Add(time.Minute)
	monitor.add(model.AgentPingSample{CollectedAt: next})
	monitor.acknowledge(sent)
	if samples := monitor.pendingSamples(); len(samples) != 1 || !samples[0].CollectedAt.Equal(next) {
		t.Fatalf("a heartbeat acknowledged a sample collected while it was in flight: %#v", samples)
	}
}
