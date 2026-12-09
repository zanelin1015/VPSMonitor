package server

import (
	"context"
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

func TestAgentIPv6RouteEndpoints(t *testing.T) {
	const clientIP = "2606:4700:4700::1111"
	const ingressIP = "2001:4860:4860::8888"
	for _, tc := range []struct {
		name, access, address, client, target string
		back                                  bool
	}{
		{name: "IPv4 only", access: "direct", address: "1.1.1.1"},
		{name: "direct dual stack", access: "direct", address: "1.1.1.1", client: clientIP, target: clientIP, back: true},
		{name: "direct IPv6 entrance", access: "direct", address: ingressIP, target: ingressIP, back: true},
		{name: "mapped IPv6 entrance", access: "nat", address: ingressIP, target: ingressIP},
		{name: "mapped IPv4 entrance on dual stack Client", access: "nat", address: "1.1.1.1", client: clientIP, back: true},
		{name: "mapped dual stack", access: "nat", address: ingressIP, client: clientIP, target: ingressIP, back: true},
		{name: "private IPv6", access: "direct", client: "fd12::1"},
		{name: "no public access", access: "none", address: ingressIP, client: clientIP},
	} {
		t.Run(tc.name, func(t *testing.T) {
			agent := model.AgentRecord{Config: model.ManagedAgentConfig{Entry: model.AgentEntryConfig{
				Connection: model.EntryConnectionConfig{PublicAddress: tc.address, PublicAccess: tc.access},
			}}}
			target, back := agentIPv6RouteEndpoints(context.Background(), agent, model.VPSSummary{PublicIPv6: tc.client})
			if target != tc.target || back != tc.back {
				t.Fatalf("got target %q and return %v", target, back)
			}
			if tc.address == ingressIP && agentNetworkTestTarget(agent, model.VPSSummary{}) != "" {
				t.Fatal("an IPv6-only entrance must not be sent as an IPv4 target")
			}
		})
	}
}

func TestAgentRouteCheckAddsIPv6ToPreviouslyClassifiedClient(t *testing.T) {
	db, err := store.NewSQLiteStore(filepath.Join(t.TempDir(), "bridge.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const agentID, ingress, returnIP = "dual-stack", "2606:4700:4700::1111", "240e:96c:6000:2100::cf"
	if _, err := testRegisterAgent(db, model.AgentRegisterRequest{AgentID: agentID}); err != nil {
		t.Fatal(err)
	}
	if _, err := testUpdateAgentConfig(db, agentID, model.ManagedAgentConfig{
		Tags: []string{"CN2"}, Entry: model.AgentEntryConfig{Connection: model.EntryConnectionConfig{PublicAddress: "1.1.1.1"}},
	}); err != nil {
		t.Fatal(err)
	}
	purposes := []string{model.AgentPurposeXrayLine}
	if err := db.UpdateAgentClassifications([]string{agentID}, model.AgentClassificationPatch{Purposes: &purposes}, "admin"); err != nil {
		t.Fatal(err)
	}
	old := completedRouteFixture(nil)
	old.Outcome = "recognized"
	old.Results[0].RouteType, old.Results[0].Lines = "optimized", []string{"CN2"}
	if claimed, err := db.ClaimAgentRouteCheck(agentID, *old); err != nil || !claimed {
		t.Fatalf("seed IPv4 route: %t, %v", claimed, err)
	}

	previousHTTP := networkTestHTTP
	t.Cleanup(func() { networkTestHTTP = previousHTTP })
	networkTestHTTP = &http.Client{Transport: supportRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		var body string
		switch r.URL.Path {
		case "/v1/probes":
			body = `[{"location":{"country":"CN","city":"Shanghai","asn":4812}},{"location":{"country":"CN","city":"Hangzhou","asn":4134}}]`
		case "/v1/measurements":
			var request struct {
				Type, Target string
				Locations    []map[string]any
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				return nil, err
			}
			if request.Type != "mtr" || request.Target != ingress || len(request.Locations) != 2 || request.Locations[0]["city"] != nil {
				return nil, fmt.Errorf("unexpected IPv6 measurement: %+v", request)
			}
			body = `{"id":"mtr6"}`
		case "/v1/measurements/mtr6":
			body = `{"status":"finished","results":[{"probe":{"country":"CN","city":"Hangzhou","asn":4134},"result":{"status":"finished","resolvedAddress":"` + ingress + `","hops":[{"resolvedAddress":"240e:1::9","asn":[4809]},{"resolvedAddress":"` + ingress + `","stats":{"total":3,"rcv":3,"avg":100}}]}}]}`
		case "/data/network-info/data.json":
			body = `{"data":{"asns":["4809"]}}`
		default:
			return nil, fmt.Errorf("unexpected endpoint %s", r.URL)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	app := &App{store: db, routeCheckSlots: make(chan struct{}, 2), config: config.ServerConfig{
		NetworkTestReturnTargetsIPv6: map[string]string{"telecom": returnIP, "unicom": "1.1.1.1", "mobile": "1.1.1.1"},
	}}
	agent, _, err := db.GetAgent(agentID)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := model.AgentSnapshot{AgentID: agentID, OS: "linux", Summary: model.VPSSummary{PublicIPv6: ingress}}
	if err := db.SaveSnapshot(snapshot); err != nil {
		t.Fatal(err)
	}
	app.maybeStartAgentRouteCheck(agent.Config, snapshot)
	var action model.XUIAction
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		actions, err := db.ListXUIActions(agentID, 5)
		if err != nil {
			t.Fatal(err)
		}
		if len(actions) > 0 {
			action = actions[0]
			break
		}
	}
	command, _ := action.Payload["command"].(string)
	if !strings.Contains(command, "mtr -6") || !strings.Contains(command, returnIP) || strings.Contains(command, "1.1.1.1") {
		t.Errorf("unexpected IPv6 return command: %q", command)
	}
	if _, err := db.CompleteXUIAction(agentID, action.ID, model.XUIActionResultRequest{
		Status: model.XUIActionStatusSucceeded, Result: map[string]any{
			"stdout": "VPSMONITOR_NETWORK_TEST telecom trace\n1 240e:1::9  1 ms\n2 " + returnIP + "  2 ms\n" +
				"VPSMONITOR_NETWORK_TEST telecom ping\n5 packets transmitted, 5 received, 0% packet loss\n",
		},
	}); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(5 * time.Second); len(app.routeCheckSlots) != 0 && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	ipv6, err := db.GetAgentNetworkTest(agentID, "route6")
	if err != nil || ipv6 == nil || ipv6.IPVersion != 6 || ipv6.CompletedAt == nil || len(ipv6.Results) != 6 {
		t.Fatalf("unexpected IPv6 route: %+v, %v", ipv6, err)
	}
	if forward, back := ipv6.Results[0], ipv6.Results[3]; forward.City != "Hangzhou" || forward.Stats == nil ||
		back.Target != returnIP || back.Stats == nil || len(back.Hops) != 2 || ipv6.Results[4].Error == "" {
		t.Fatalf("unexpected carrier results: %+v", ipv6.Results)
	}
	plan := planAgentRouteRetry(ipv6)
	if len(plan.forward) != 2 || len(plan.back) != 2 || plan.forward[0].Name != "unicom" {
		t.Fatalf("unexpected IPv6 retry plan: %+v", plan)
	}
	if claimed, err := db.ClaimAgentRouteRetry(agentID, *ipv6, time.Now().UTC()); err != nil || !claimed {
		t.Fatalf("claim IPv6 retry: %t, %v", claimed, err)
	}
	ipv4, err := db.GetAgentNetworkTest(agentID, "route")
	if err != nil || ipv4 == nil || ipv4.RetryStartedAt != nil || !ipv4.StartedAt.Equal(old.StartedAt) {
		t.Fatalf("existing IPv4 route affected: %+v, %v", ipv4, err)
	}
	view := model.GlobalDashboardView{Agents: []model.DashboardAgentView{{AgentID: agentID}}}
	app.populateDashboardRouteChecks(model.AdminUser{Role: model.AdminRoleRoot}, &view)
	if paths := view.Agents[0].RoutePaths; len(paths) != 7 || paths[0].IPVersion == 6 || paths[1].IPVersion != 6 {
		t.Fatalf("unexpected dashboard route summaries: %+v", paths)
	}
}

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
			if r.Method != http.MethodPost || request.Target != "1.1.1.1" {
				return nil, fmt.Errorf("unexpected provider request: %+v", request)
			}
			if _, ok := request.Options["ipVersion"]; ok {
				return nil, fmt.Errorf("Globalping rejects ipVersion for literal IP targets")
			}
			postedTypes <- request.Type
			switch {
			case len(request.Locations) == 3 && request.Locations[1].ASN == 4837 && request.Locations[1].Limit == 1:
				body = fmt.Sprintf(`{"id":%q}`, request.Type)
			case len(request.Locations) == 2 && request.Locations[0].ASN == 4134 && request.Locations[1].ASN == 56040:
				body = `{"id":"mtr-retry"}`
			default:
				return nil, fmt.Errorf("unexpected selected carriers: %+v", request.Locations)
			}
		case "/v1/measurements/mtr":
			body = `{"status":"finished","results":[{"probe":{"country":"CN","city":"Wuhan","asn":4837},"result":{"status":"finished","resolvedAddress":"1.1.1.1","hops":[{"resolvedAddress":"218.105.2.197","asn":[9929]},{"resolvedAddress":"162.219.85.6"},{"resolvedAddress":"1.1.1.1","stats":{"total":3,"rcv":3,"avg":158}}]}}]}`
		case "/v1/measurements/mtr-retry":
			body = `{"status":"finished","results":[
			  {"probe":{"country":"CN","city":"Shanghai","asn":4134},"result":{"status":"finished","resolvedAddress":"1.1.1.1","hops":[{"resolvedAddress":"59.43.189.37","asn":[4809]},{"resolvedAddress":"1.1.1.1","stats":{"total":3,"rcv":3,"avg":150}}]}},
			  {"probe":{"country":"CN","city":"Guangzhou","asn":56040},"result":{"status":"finished","resolvedAddress":"1.1.1.1","hops":[{"resolvedAddress":"223.120.2.1","asn":[58807]},{"resolvedAddress":"1.1.1.1","stats":{"total":3,"rcv":3,"avg":160}}]}}]}`
		case "/data/network-info/data.json":
			switch r.URL.Query().Get("resource") {
			case "61.164.6.189":
				body = `{"data":{"asns":["4809"]}}`
			case "218.105.2.197":
				body = `{"data":{"asns":["9929"]}}`
			case "223.120.2.1":
				body = `{"data":{"asns":["58807"]}}`
			default:
				return nil, fmt.Errorf("unexpected IP enrichment: %s", r.URL.RawQuery)
			}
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
	request(http.MethodPost, "route", http.StatusConflict)
	request(http.MethodPut, "route", http.StatusMethodNotAllowed)
	purposes := []string{model.AgentPurposeDomesticEntry}
	if err := db.UpdateAgentClassifications([]string{agentID}, model.AgentClassificationPatch{Purposes: &purposes}, "admin"); err != nil {
		t.Fatal(err)
	}
	heartbeat()
	if len(app.routeCheckSlots) != 0 || request(http.MethodGet, "route", http.StatusOK).Run != nil {
		t.Fatal("domestic entry must not start a route check")
	}
	purposes = []string{model.AgentPurposeXrayLine}
	if err := db.UpdateAgentClassifications([]string{agentID}, model.AgentClassificationPatch{Purposes: &purposes}, "admin"); err != nil {
		t.Fatal(err)
	}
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
	view, err := app.dashboardViewForAdmin(admin)
	if err != nil || len(view.Agents) != 1 {
		t.Fatalf("load dashboard: %v, %+v", err, view.Agents)
	}
	paths := view.Agents[0].RoutePaths
	if len(paths) != 6 || paths[0].Status != "failed" ||
		paths[1].Direction != "forward" || paths[1].Carrier != "unicom" || !slices.Equal(paths[1].Lines, []string{"9929/10099"}) ||
		paths[3].Direction != "return" || paths[3].Carrier != "telecom" || !slices.Equal(paths[3].Lines, []string{"CN2"}) {
		t.Fatalf("unexpected dashboard route paths: %+v", paths)
	}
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
	if !request(http.MethodGet, "route", http.StatusOK).CanRetry {
		t.Fatal("partial check should allow manual retry")
	}
	pending := request(http.MethodPost, "route", http.StatusAccepted)
	if !pending.Retrying || pending.CanRetry || pending.Run.CompletedAt == nil || len(pending.Run.Results) != 6 {
		t.Fatalf("retry should keep the previous results visible: %+v", pending)
	}
	request(http.MethodPost, "route", http.StatusConflict)
	wait(func() bool {
		actions, err := db.ListXUIActions(agentID, 5)
		if err != nil {
			t.Fatal(err)
		}
		if len(actions) < 2 {
			return false
		}
		action := actions[0]
		command := action.Payload["command"].(string)
		if len(actions) != 2 || action.CreatedByAccountID != admin.ID ||
			strings.Contains(command, "VPSMONITOR_NETWORK_TEST telecom") ||
			!strings.Contains(command, "VPSMONITOR_NETWORK_TEST unicom mtr") ||
			!strings.Contains(command, "VPSMONITOR_NETWORK_TEST mobile mtr") {
			t.Fatalf("unexpected manual return action: %+v", action)
		}
		_, err = db.CompleteXUIAction(agentID, action.ID, model.XUIActionResultRequest{
			Status: model.XUIActionStatusSucceeded,
			Result: map[string]any{
				"stdout": "VPSMONITOR_NETWORK_TEST unicom mtr\n" +
					`{"report":{"hubs":[{"host":"218.105.2.197"},{"host":"9.9.9.9"}]}}` +
					"\nVPSMONITOR_NETWORK_TEST mobile mtr\n" +
					`{"report":{"hubs":[{"host":"223.120.2.1"},{"host":"8.8.4.4"}]}}`,
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		return true
	})
	wait(func() bool { return len(app.routeCheckSlots) == 0 })
	retried := request(http.MethodGet, "route", http.StatusOK)
	if retried.Retrying || retried.CanRetry || retried.Run.Outcome != "recognized" || !retried.Run.CompletedAt.After(*route.CompletedAt) ||
		retried.Run.LastRetry == nil || retried.Run.LastRetry.Checked != 4 || len(retried.Run.LastRetry.Failures) != 0 ||
		!slices.Equal(retried.Run.Results[1].Lines, []string{"9929/10099"}) ||
		retried.Run.Results[3].Stats == nil || retried.Run.Results[3].Stats.Loss != 20 ||
		!slices.Equal(retried.Run.Results[5].Lines, []string{"CMIN2"}) {
		t.Fatalf("unexpected result after retry: %+v, paths: %+v", retried.Run, retried.Run.Results)
	}
	if len(postedTypes) != 1 || <-postedTypes != "mtr" {
		t.Fatal("manual retry should send one forward measurement")
	}
	request(http.MethodPost, "route", http.StatusConflict)
	request(http.MethodPost, "ping", http.StatusNotFound)
	request(http.MethodGet, "ping", http.StatusNotFound)
}

func TestRouteRetryKeepsActualFailureReasons(t *testing.T) {
	old := []model.AgentNetworkTestPath{
		{Carrier: "telecom", Direction: "forward", RouteType: "optimized", Lines: []string{"CN2"}, Stats: &model.AgentNetworkStats{Loss: 100}},
		{Carrier: "unicom", Direction: "return", RouteType: "optimized", Lines: []string{"9929"}},
	}
	retried := []model.AgentNetworkTestPath{
		{Carrier: "telecom", Direction: "forward", Error: "当前没有可用的运营商探针"},
		{Carrier: "mobile", Direction: "return", Error: "回程测试超时，请检查 Client 是否在线"},
		{Carrier: "unicom", Direction: "forward", RouteType: "unknown"},
		{Carrier: "mobile", Direction: "forward", Stats: &model.AgentNetworkStats{Loss: 100}},
	}
	paths, attempt := mergeRetriedRoutePaths(old, retried)
	want := []model.AgentNetworkRetryFailure{
		{Carrier: "telecom", Direction: "forward", Reason: "当前没有可用的运营商探针", KeptPreviousLine: true},
		{Carrier: "mobile", Direction: "return", Reason: "回程测试超时，请检查 Client 是否在线"},
		{Carrier: "unicom", Direction: "forward", Reason: "未识别线路类型"},
		{Carrier: "mobile", Direction: "forward", Reason: "目标未响应"},
	}
	if attempt.Checked != 4 || !slices.Equal(attempt.Failures, want) {
		t.Fatalf("unexpected retry issues: %+v", attempt)
	}
	if !slices.Equal(paths[0].Lines, []string{"CN2"}) || paths[0].Error != want[0].Reason ||
		!slices.Equal(paths[1].Lines, []string{"9929"}) || paths[1].Error != "" {
		t.Fatalf("retry should preserve recognized paths: %+v", paths)
	}
}

func TestDashboardRoutePathsReadLegacyTraces(t *testing.T) {
	db, err := store.NewSQLiteStore(filepath.Join(t.TempDir(), "bridge.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	app := &App{store: db}
	const agentID = "legacy-route-client"
	if _, err := testRegisterAgent(db, model.AgentRegisterRequest{AgentID: agentID}); err != nil {
		t.Fatal(err)
	}
	run := completedRouteFixture([]model.AgentNetworkTestHop{{IP: "59.43.189.37"}, {IP: "1.0.0.1"}})
	run.Results = append(run.Results, model.AgentNetworkTestPath{
		Carrier: "mobile", Direction: "forward", Target: "1.1.1.1",
		Hops: []model.AgentNetworkTestHop{{IP: "223.120.2.1", ASN: 58807}}, Stats: &model.AgentNetworkStats{Loss: 100},
	}, model.AgentNetworkTestPath{
		Carrier: "unicom", Direction: "forward", Hops: []model.AgentNetworkTestHop{{IP: "162.219.85.6", ASN: 10099}},
	})
	if claimed, err := db.ClaimAgentRouteCheck(agentID, *run); err != nil || !claimed {
		t.Fatalf("seed legacy test result: %t, %v", claimed, err)
	}
	root := model.AdminUser{Role: model.AdminRoleRoot}
	view, err := app.dashboardTopologyViewForAdmin(root)
	if err != nil || len(view.Agents) != 1 {
		t.Fatalf("load topology dashboard: %v, %+v", err, view.Agents)
	}
	paths := view.Agents[0].RoutePaths
	if len(paths) != 3 || paths[0].Direction != "return" || !slices.Equal(paths[0].Lines, []string{"CN2"}) ||
		paths[1].Status != "unreachable" || !slices.Equal(paths[1].Lines, []string{"CMIN2"}) ||
		paths[2].Status != "completed" || len(paths[2].Lines) != 0 {
		t.Fatalf("unexpected legacy route paths: %+v", paths)
	}
	saved, err := db.GetAgentNetworkTest(agentID, "route")
	if err != nil || saved == nil || len(saved.Results[0].Lines) != 0 {
		t.Fatalf("reading the dashboard changed the saved run: %+v, %v", saved, err)
	}
	view, err = app.dashboardViewForAdmin(model.AdminUser{Role: model.AdminRoleOperator})
	if err != nil || len(view.Agents) != 1 || len(view.Agents[0].RoutePaths) != 0 {
		t.Fatalf("operator must not receive route results: %+v, %v", view.Agents, err)
	}
}

func TestAgentRouteCheckUsesSavedResultsAndSkipsIneligibleClients(t *testing.T) {
	db, err := store.NewSQLiteStore(filepath.Join(t.TempDir(), "bridge.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	app := &App{store: db}
	xray := []string{model.AgentPurposeXrayLine}
	public := model.EntryConnectionConfig{PublicAddress: "1.1.1.1"}
	for _, tc := range []struct {
		name        string
		purposes    []string
		tags        []string
		connection  model.EntryConnectionConfig
		previousRun *model.AgentNetworkTest
		outcome     string
		lines       []string
	}{
		{name: "unclassified", connection: public},
		{name: "optimized relay", purposes: []string{"optimized_relay"}, connection: public},
		{name: "domestic entry and xray", purposes: []string{model.AgentPurposeDomesticEntry, model.AgentPurposeXrayLine}, connection: public},
		{name: "domestic entry tag and xray", purposes: xray, tags: []string{"国内入口"}, connection: public},
		{name: "domestic entry with an old check", purposes: []string{model.AgentPurposeDomesticEntry}, connection: public,
			previousRun: completedRouteFixture([]model.AgentNetworkTestHop{{IP: "59.43.189.37"}, {IP: "1.0.0.1"}})},
		{name: "classified IX relay", purposes: []string{model.AgentPurposeIXRelay, model.AgentPurposeXrayLine}, connection: public},
		{name: "legacy IX tag", purposes: xray, tags: []string{"IX"}, connection: public},
		{name: "IX only", purposes: xray, connection: model.EntryConnectionConfig{PublicAccess: "none", IXEnabled: true}},
		{name: "already classified", purposes: xray, tags: []string{"CN2 GIA"}, connection: public},
		{name: "no public entrance", purposes: xray, connection: model.EntryConnectionConfig{PublicAccess: "none"}},
		{name: "server restart during check", purposes: xray, connection: public,
			previousRun: &model.AgentNetworkTest{Target: "1.1.1.1", StartedAt: time.Now().UTC().Add(-10 * time.Minute)}, outcome: "failed"},
		{name: "unrecognized legacy check", purposes: xray, connection: public,
			previousRun: completedRouteFixture([]model.AgentNetworkTestHop{{IP: "218.30.48.49", ASN: 4134}, {IP: "1.0.0.1"}}), outcome: "failed"},
		{name: "recognizable legacy check", purposes: xray, connection: public,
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
			if err != nil || (tc.previousRun == nil && run != nil) ||
				(tc.previousRun != nil && (run == nil || run.CompletedAt == nil || run.Outcome != tc.outcome || !run.StartedAt.Equal(tc.previousRun.StartedAt))) {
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
