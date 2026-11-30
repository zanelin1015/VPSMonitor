package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"bridge-core/internal/config"
	"bridge-core/internal/model"
	"bridge-core/internal/networktest"
	"bridge-core/internal/store"
)

func TestNetworkTestClassificationUsesIntermediateEvidence(t *testing.T) {
	target := "1.1.1.1"
	for _, test := range []struct {
		name  string
		hops  []model.AgentNetworkTestHop
		kind  string
		lines []string
	}{
		{"unicom with partial trace", []model.AgentNetworkTestHop{{IP: "218.105.2.197", ASN: 9929}, {}, {IP: "162.219.85.6", ASN: 10099}}, "optimized", []string{"9929/10099"}},
		{"international alone", []model.AgentNetworkTestHop{{IP: "162.219.85.6", ASN: 10099}}, "unknown", []string{"联通国际 10099"}},
		{"destination ASN alone", []model.AgentNetworkTestHop{{IP: target, ASN: 4809}}, "unknown", nil},
		{"incomplete ordinary path", []model.AgentNetworkTestHop{{IP: "219.158.32.6", ASN: 4837}, {}, {IP: target}}, "unknown", nil},
		{"repeated hop is not corroboration", []model.AgentNetworkTestHop{{IP: "219.158.32.6", ASN: 4837}, {IP: "219.158.32.6", ASN: 4837}, {}, {IP: "23.1.1.1", ASN: 20940}, {IP: target}}, "unknown", nil},
		{"ordinary path", []model.AgentNetworkTestHop{{IP: "219.158.32.6", ASN: 4837}, {IP: "23.1.1.1", ASN: 20940}, {IP: target}}, "standard", []string{"联通 169"}},
		{"China Telecom with missing hop and ASN", []model.AgentNetworkTestHop{
			{IP: "192.168.5.1"}, {IP: "100.64.0.1"}, {}, {IP: "202.97.55.202", ASN: 4134},
			{IP: "202.97.93.138", ASN: 4134}, {IP: "202.97.59.106", ASN: 4134},
			{IP: "63.222.112.181"}, {IP: "202.97.59.142", ASN: 4134}, {IP: "94.241.161.1", ASN: 149513}, {IP: target},
		}, "standard", []string{"电信 163"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := model.AgentNetworkTestPath{Target: target, Hops: test.hops}
			classifyNetworkTestPath(&path)
			if path.RouteType != test.kind || !slices.Equal(path.Lines, test.lines) {
				t.Fatalf("got %q %v, want %q %v", path.RouteType, path.Lines, test.kind, test.lines)
			}
		})
	}
}

func TestAgentHeartbeatChecksRouteOnceAndStoresBothDirections(t *testing.T) {
	db, err := store.NewSQLiteStore(filepath.Join(t.TempDir(), "bridge.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.EnsureAdminAccount("admin", "password123"); err != nil {
		t.Fatal(err)
	}
	admin, _, err := db.AuthenticateAdmin("admin", "password123")
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := db.CreateAdminSession(admin, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	const agentID = "network-agent"
	registered, err := testRegisterAgent(db, model.AgentRegisterRequest{AgentID: agentID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := testUpdateAgentConfig(db, agentID, model.ManagedAgentConfig{
		Entry: model.AgentEntryConfig{Connection: model.EntryConnectionConfig{PublicAddress: "1.1.1.1"}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.CreateTelegramBot(model.TelegramBotRequest{Name: "Test", BotToken: "fake-test-token", ChatID: "123", Enabled: true}, 0); err != nil {
		t.Fatal(err)
	}
	app := &App{store: db, config: config.ServerConfig{
		NetworkTestReturnTargets: map[string]string{"telecom": "1.0.0.1", "unicom": "9.9.9.9", "mobile": "8.8.4.4"},
	}, routeCheckSlots: make(chan struct{}, 2), alerts: newAlertService(db)}
	notifications := make(chan string, 2)
	app.alerts.http.Transport = supportRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		var message map[string]string
		if err := json.NewDecoder(r.Body).Decode(&message); err != nil {
			return nil, err
		}
		notifications <- message["text"]
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"ok":true}`))}, nil
	})

	originalHTTP := networkTestHTTP
	t.Cleanup(func() { networkTestHTTP = originalHTTP })
	postedTypes := make(chan string, 2)
	networkTestHTTP = &http.Client{Transport: supportRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		var body string
		switch r.URL.Path {
		case "/v1/probes":
			body = `[{"location":{"country":"CN","city":"Shanghai","asn":4134}},{"location":{"country":"CN","city":"Wuhan","asn":4837}},{"location":{"country":"CN","city":"Guangzhou","asn":56040}}]`
		case "/v1/measurements":
			var request struct {
				Type      string                  `json:"type"`
				Target    string                  `json:"target"`
				Locations []networktest.Selection `json:"locations"`
				Options   map[string]int          `json:"measurementOptions"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				return nil, err
			}
			if r.Method != http.MethodPost || request.Target != "1.1.1.1" || len(request.Locations) != 3 || request.Locations[1].ASN != 4837 || request.Locations[1].Limit != 1 {
				return nil, fmt.Errorf("unexpected provider request: %+v", request)
			}
			if _, ok := request.Options["ipVersion"]; ok {
				return nil, fmt.Errorf("Globalping rejects ipVersion for literal IP targets")
			}
			postedTypes <- request.Type
			body = fmt.Sprintf(`{"id":%q}`, request.Type)
		case "/v1/measurements/mtr":
			body = `{"status":"finished","results":[{"probe":{"country":"CN","city":"Wuhan","asn":4837},"result":{"status":"finished","resolvedAddress":"1.1.1.1","hops":[{"resolvedAddress":"218.105.2.197","asn":[9929]},{"resolvedAddress":"162.219.85.6"},{"resolvedAddress":"1.1.1.1","stats":{"total":3,"rcv":3,"avg":158}}]}}]}`
		case "/data/network-info/data.json":
			if r.URL.Query().Get("resource") != "61.164.6.189" {
				return nil, fmt.Errorf("unexpected IP enrichment: %s", r.URL.RawQuery)
			}
			body = `{"data":{"asns":["4809"]}}`
		default:
			return nil, fmt.Errorf("unexpected provider endpoint %s", r.URL)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	request := func(method, kind string, status int) networkTestView {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1/agents/"+agentID+"/network-tests/"+kind, strings.NewReader("{}"))
		req.AddCookie(&http.Cookie{Name: adminSessionCookieName, Value: session})
		rec := httptest.NewRecorder()
		app.handleAgentByID(rec, req)
		if rec.Code != status {
			t.Fatalf("%s %s status %d: %s", method, kind, rec.Code, rec.Body.String())
		}
		var view networkTestView
		if err := json.NewDecoder(rec.Body).Decode(&view); err != nil {
			t.Fatal(err)
		}
		return view
	}
	wait := func(check func() bool) {
		t.Helper()
		for deadline := time.Now().Add(6 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			if check() {
				return
			}
		}
		t.Fatal("network test did not complete")
	}

	heartbeat := func() {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/agents/"+agentID+"/heartbeat", strings.NewReader(`{"os":"linux"}`))
		req.Header.Set("X-Agent-Token", registered.AgentToken)
		rec := httptest.NewRecorder()
		app.handleAgentByID(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("heartbeat %d: %s", rec.Code, rec.Body.String())
		}
	}
	request(http.MethodPost, "route", http.StatusMethodNotAllowed)
	heartbeat()
	var started *model.AgentNetworkTest
	wait(func() bool {
		started = request(http.MethodGet, "route", http.StatusOK).Run
		return started != nil
	})
	if !started.IncludeReturn || started.CompletedAt != nil {
		t.Fatalf("unexpected started route test: %+v", started)
	}
	heartbeat()
	wait(func() bool {
		actions, err := db.ListXUIActions(agentID, 5)
		if err != nil {
			t.Fatal(err)
		}
		if len(actions) == 0 {
			return false
		}
		if len(actions) != 1 || actions[0].CreatedByRole != "system" || !strings.Contains(actions[0].Payload["command"].(string), "mtr -4 -n -r --json") {
			t.Fatalf("unexpected return action: %+v", actions)
		}
		_, err = db.CompleteXUIAction(agentID, actions[0].ID, model.XUIActionResultRequest{
			Status: model.XUIActionStatusSucceeded,
			Result: map[string]any{
				"stdout": "VPSMONITOR_NETWORK_TEST telecom mtr\n" +
					`{"report":{"hubs":[{"host":"61.164.6.189"},{"host":"1.0.0.1"}]}}` +
					"\nVPSMONITOR_NETWORK_TEST telecom ping\n" +
					"5 packets transmitted, 4 received, 20% packet loss\nrtt min/avg/max/mdev = 151.000/155.500/170.000/2.000 ms\n",
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		return true
	})
	var route *model.AgentNetworkTest
	wait(func() bool {
		route = request(http.MethodGet, "route", http.StatusOK).Run
		return route != nil && route.CompletedAt != nil
	})
	if len(route.Results) != 6 || !slices.Equal(route.Results[1].Lines, []string{"9929/10099"}) ||
		!slices.Equal(route.Results[3].Lines, []string{"CN2"}) || route.Results[3].Stats == nil || route.Results[3].Stats.Loss != 20 {
		t.Fatalf("unexpected stored route result: %+v", route.Results)
	}
	if route.Outcome != "partial" || !route.StartedAt.Equal(started.StartedAt) {
		t.Fatalf("unexpected finalized route result: %+v", route)
	}
	if got := <-postedTypes; got != "mtr" {
		t.Fatalf("unexpected route provider type: %s", got)
	}
	cfg, _, err := db.GetAgentConfig(agentID)
	if err != nil || cfg.Entry.Classification == nil || !slices.Equal(cfg.Entry.Classification.NetworkLines, []string{"9929/10099", "CN2"}) {
		t.Fatalf("recognized routes not saved on Client: %+v, %v", cfg.Entry.Classification, err)
	}
	wait(func() bool { return len(app.routeCheckSlots) == 0 })
	select {
	case message := <-notifications:
		if !strings.Contains(message, "电信去程") || !strings.Contains(message, "1.1.1.1") {
			t.Fatalf("unexpected Telegram notification: %s", message)
		}
	default:
		t.Fatal("missing Telegram notification")
	}
	restartedApp := &App{store: db, alerts: app.alerts}
	if err := restartedApp.checkAgentRoute(model.AgentSnapshot{AgentID: agentID, OS: "linux"}); err != nil {
		t.Fatal(err)
	}
	if len(postedTypes) != 0 || len(notifications) != 0 {
		t.Fatal("repeated a saved route check or notification")
	}
	request(http.MethodPost, "ping", http.StatusNotFound)
	request(http.MethodGet, "ping", http.StatusNotFound)
}

func TestAgentRouteCheckUsesSavedResultsAndSkipsIneligibleClients(t *testing.T) {
	db, err := store.NewSQLiteStore(filepath.Join(t.TempDir(), "bridge.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	app := &App{store: db}
	for _, tc := range []struct {
		name        string
		purposes    []string
		tags        []string
		connection  model.EntryConnectionConfig
		previousRun *model.AgentNetworkTest
		outcome     string
		lines       []string
	}{
		{name: "classified IX relay", purposes: []string{model.AgentPurposeIXRelay}, connection: model.EntryConnectionConfig{PublicAddress: "1.1.1.1"}},
		{name: "legacy IX tag", tags: []string{"IX"}, connection: model.EntryConnectionConfig{PublicAddress: "1.1.1.1"}},
		{name: "IX only", connection: model.EntryConnectionConfig{PublicAccess: "none", IXEnabled: true}},
		{name: "already classified", tags: []string{"CN2 GIA"}, connection: model.EntryConnectionConfig{PublicAddress: "1.1.1.1"}},
		{name: "no public entrance", connection: model.EntryConnectionConfig{PublicAccess: "none"}},
		{name: "server restart during check", connection: model.EntryConnectionConfig{PublicAddress: "1.1.1.1"},
			previousRun: &model.AgentNetworkTest{Target: "1.1.1.1", StartedAt: time.Now().UTC().Add(-10 * time.Minute)}, outcome: "failed"},
		{name: "unrecognized legacy check", connection: model.EntryConnectionConfig{PublicAddress: "1.1.1.1"},
			previousRun: completedRouteFixture([]model.AgentNetworkTestHop{{IP: "218.30.48.49", ASN: 4134}, {IP: "1.0.0.1"}}), outcome: "failed"},
		{name: "recognizable legacy check", connection: model.EntryConnectionConfig{PublicAddress: "1.1.1.1"},
			previousRun: completedRouteFixture([]model.AgentNetworkTestHop{{}, {IP: "59.43.189.37"}, {IP: "1.0.0.1"}}),
			outcome:     "recognized", lines: []string{"CN2"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			agentID := strings.ReplaceAll(tc.name, " ", "-")
			if _, err := testRegisterAgent(db, model.AgentRegisterRequest{AgentID: agentID}); err != nil {
				t.Fatal(err)
			}
			cfg := model.ManagedAgentConfig{Tags: tc.tags, Entry: model.AgentEntryConfig{Connection: tc.connection}}
			if _, err := testUpdateAgentConfig(db, agentID, cfg); err != nil {
				t.Fatal(err)
			}
			if err := db.UpdateAgentClassifications([]string{agentID}, model.AgentClassificationPatch{Purposes: &tc.purposes}, "admin"); err != nil {
				t.Fatal(err)
			}
			if tc.previousRun != nil {
				if claimed, err := db.ClaimAgentRouteCheck(agentID, *tc.previousRun); err != nil || !claimed {
					t.Fatalf("seed test result: %t, %v", claimed, err)
				}
			}
			for range 2 {
				if err := app.checkAgentRoute(model.AgentSnapshot{AgentID: agentID, OS: "linux"}); err != nil {
					t.Fatal(err)
				}
			}
			run, err := db.GetAgentNetworkTest(agentID, "route")
			if err != nil || (tc.outcome == "" && run != nil) ||
				(tc.outcome != "" && (run == nil || run.CompletedAt == nil || run.Outcome != tc.outcome || !run.StartedAt.Equal(tc.previousRun.StartedAt))) {
				t.Fatalf("unexpected saved route check: %+v, %v", run, err)
			}
			saved, _, err := db.GetAgentConfig(agentID)
			if err != nil || !slices.Equal(saved.Entry.Classification.NetworkLines, tc.lines) || !saved.Entry.Classification.AssignmentPurposesSet {
				t.Fatalf("unexpected classification: %+v, %v", saved.Entry.Classification, err)
			}
		})
	}
}

func completedRouteFixture(hops []model.AgentNetworkTestHop) *model.AgentNetworkTest {
	now := time.Now().UTC()
	return &model.AgentNetworkTest{
		StartedAt: now.Add(-time.Minute), CompletedAt: &now, Target: "1.1.1.1", IncludeReturn: true,
		Results: []model.AgentNetworkTestPath{{Carrier: "telecom", Direction: "return", Target: "1.0.0.1", Hops: hops}},
	}
}
