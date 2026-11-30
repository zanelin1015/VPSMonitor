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
		{"ordinary path", []model.AgentNetworkTestHop{{IP: "219.158.32.6", ASN: 4837}, {IP: "23.1.1.1", ASN: 20940}, {IP: target}}, "standard", []string{"联通 169"}},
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

func TestAgentNetworkTestsStoreBothDirectionsAndIndependentPing(t *testing.T) {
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
	if _, err := testRegisterAgent(db, model.AgentRegisterRequest{AgentID: agentID}); err != nil {
		t.Fatal(err)
	}
	if _, err := testUpdateAgentConfig(db, agentID, model.ManagedAgentConfig{
		Entry: model.AgentEntryConfig{Connection: model.EntryConnectionConfig{PublicAddress: "1.1.1.1"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveSnapshot(model.AgentSnapshot{AgentID: agentID, OS: "linux", ReportedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	app := &App{store: db, config: config.ServerConfig{
		NetworkTestReturnTargets: map[string]string{"telecom": "1.0.0.1", "unicom": "9.9.9.9", "mobile": "8.8.4.4"},
	}}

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
		case "/v1/measurements/ping":
			body = `{"status":"finished","results":[{"probe":{"country":"CN","city":"Guangzhou","asn":56040},"result":{"status":"finished","resolvedAddress":"1.1.1.1","stats":{"total":5,"rcv":0,"avg":0}}}]}`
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

	completedAt := time.Now().UTC()
	if err := db.SaveAgentNetworkTest(agentID, "route", model.AgentNetworkTest{
		Target: "1.1.1.1", StartedAt: completedAt.Add(-time.Minute), CompletedAt: &completedAt, IncludeReturn: true,
		Results: []model.AgentNetworkTestPath{{
			Carrier: "telecom", Direction: "return", Target: "101.94.166.1", RouteType: "unknown",
			Hops: []model.AgentNetworkTestHop{
				{}, {IP: "218.30.48.49", ASN: 4134}, {IP: "59.43.189.37"}, {IP: "59.43.39.177"},
				{IP: "59.43.159.97"}, {IP: "101.95.42.94", ASN: 4812}, {IP: "101.94.166.1"},
			},
		}},
	}); err != nil {
		t.Fatal(err)
	}
	saved := request(http.MethodGet, "route", http.StatusOK).Run
	if saved == nil || len(saved.Results) != 1 || saved.Results[0].RouteType != "optimized" ||
		!slices.Equal(saved.Results[0].Lines, []string{"CN2"}) || saved.Results[0].Hops[2].ASN != 4809 {
		t.Fatalf("existing CN2 trace was not reclassified: %+v", saved)
	}

	started := request(http.MethodPost, "route", http.StatusAccepted)
	if started.Run == nil || !started.Run.IncludeReturn || started.Run.CompletedAt != nil {
		t.Fatalf("unexpected started route test: %+v", started.Run)
	}
	duplicate := request(http.MethodPost, "route", http.StatusAccepted)
	if duplicate.Run == nil || !duplicate.Run.StartedAt.Equal(started.Run.StartedAt) {
		t.Fatal("second submit started another route test")
	}
	wait(func() bool {
		actions, err := db.ListXUIActions(agentID, 5)
		if err != nil {
			t.Fatal(err)
		}
		if len(actions) == 0 {
			return false
		}
		if len(actions) != 1 || !strings.Contains(actions[0].Payload["command"].(string), "mtr -4 -n -r --json") {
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
	if got := <-postedTypes; got != "mtr" {
		t.Fatalf("unexpected route provider type: %s", got)
	}

	request(http.MethodPost, "ping", http.StatusAccepted)
	var ping *model.AgentNetworkTest
	wait(func() bool {
		ping = request(http.MethodGet, "ping", http.StatusOK).Run
		return ping != nil && ping.CompletedAt != nil
	})
	if ping.IncludeReturn || len(ping.Results) != 3 || ping.Results[2].Stats == nil || ping.Results[2].Stats.Loss != 100 || ping.Results[2].Stats.AverageMS != nil {
		t.Fatalf("unexpected stored ping result: %+v", ping)
	}
	if got := <-postedTypes; got != "ping" {
		t.Fatalf("unexpected ping provider type: %s", got)
	}
	actions, err := db.ListXUIActions(agentID, 5)
	if err != nil || len(actions) != 1 {
		t.Fatalf("forward-only ping queued a return action: %v, %v", actions, err)
	}
}
