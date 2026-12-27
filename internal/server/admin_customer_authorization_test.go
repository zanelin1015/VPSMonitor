package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"bridge-core/internal/model"
)

const batchAuthorizationPath = "/batch-authorization"

func newAuthorizationFixture(t *testing.T) (*customerOwnerFixture, model.CustomerAssignmentRequest) {
	t.Helper()
	f := newCustomerOwnerFixture(t)
	rule := func(id string, port int, target string, dest int) model.RealmForwardRule {
		return model.RealmForwardRule{ID: id, Enabled: true, Network: "tcp", ListenPort: port, TargetAgentID: target, TargetPort: dest}
	}
	realm := func(rules ...model.RealmForwardRule) model.AgentEntryConfig {
		return model.AgentEntryConfig{PortForwarding: model.RealmForwardConfig{Enabled: true, Backend: "realm", Rules: rules}}
	}
	for id, entry := range map[string]model.AgentEntryConfig{
		"gz1": realm(rule("a", 20001, "ix", 15601)),
		"gz2": realm(rule("b", 20001, "ix", 15601), rule("c", 20002, "hk", 443)),
		"ix":  realm(rule("ix-hk", 15601, "hk", 443)),
		"ha": {HAProxy: model.HAProxyConfig{Enabled: true, Rules: []model.HAProxyRule{{
			ID: "ha-gz", Enabled: true, ListenPort: 10001, Primary: model.HAProxyRealmTarget{AgentID: "ix", RealmRuleID: "ix-hk", Port: 15601},
		}}}},
		"broken": realm(rule("broken", 20001, "missing", 443)),
		"hk":     {}, "other": {},
	} {
		if _, err := testRegisterAgent(f.s, model.AgentRegisterRequest{AgentID: id}); err != nil {
			t.Fatal(err)
		}
		entry.ImportDomain = id + ".example.com"
		if _, err := testUpdateAgentConfig(f.s, id, model.ManagedAgentConfig{AgentID: id, Entry: entry}); err != nil {
			t.Fatal(err)
		}
		snapshot := model.AgentSnapshot{AgentID: id, ReportedAt: time.Now().UTC()}
		if id == "hk" || id == "other" {
			snapshot.XUI = &model.XUISnapshot{Inbounds: []map[string]any{
				{"id": 7, "port": 443, "tag": "in-7", "enable": true, "protocol": "vless", "settings": `{"clients":[{"id":"stable-att","email":"ATT","enable":true}]}`},
				{"id": 8, "port": 444, "tag": "in-8", "enable": true, "protocol": "vless", "settings": `{"clients":[{"id":"stable-att","email":"ATT","enable":true}]}`},
			}}
		}
		if err := f.s.SaveSnapshot(snapshot); err != nil {
			t.Fatal(err)
		}
	}
	return f, model.CustomerAssignmentRequest{AgentID: "hk", InboundID: 7, InboundTag: "in-7", ClientID: "stable-att", ClientEmail: "ATT", PublicClientName: "HK - ATT"}
}

func authorizationRows(t *testing.T, f *customerOwnerFixture, token string, req customerAuthorizationRequest) map[int64]customerAuthorizationRow {
	t.Helper()
	w := f.request(token, http.MethodPost, batchAuthorizationPath, req, http.StatusOK)
	var rows []customerAuthorizationRow
	if err := json.Unmarshal(w.Body.Bytes(), &rows); err != nil {
		t.Fatal(err)
	}
	result := make(map[int64]customerAuthorizationRow)
	for _, row := range rows {
		if _, duplicate := result[row.ID]; duplicate {
			t.Fatalf("duplicate result for %d", row.ID)
		}
		result[row.ID] = row
	}
	return result
}

func TestCustomerBatchAuthorizationMultiEntrance(t *testing.T) {
	f, target := newAuthorizationFixture(t)
	tt := f.customer(f.root, "TT", nil)
	other := f.customer(f.root, "new-account", nil)
	price := 28.0
	for _, grant := range []model.CustomerAssignmentRequest{
		{AgentID: "gz1", InboundID: 20001, InboundTag: "MOE-IX-HK", ClientID: "stable-att", ClientEmail: "renamed", PriceMode: "override", RevenueAmount: &price},
		{AgentID: "gz2", InboundID: 20001, InboundTag: "MOE-IX-HK", ClientID: "stable-att", ClientEmail: "ATT"},
		{AgentID: "gz2", InboundID: 20002, InboundTag: "YT-CNIX-HK", ClientEmail: "att"},
	} {
		if _, err := f.s.CreateCustomerAssignment(tt.ID, grant); err != nil {
			t.Fatal(err)
		}
	}
	before, err := f.s.ListCustomerAssignments(tt.ID)
	if err != nil {
		t.Fatal(err)
	}
	req := customerAuthorizationRequest{Target: target, Preview: true}
	rows := authorizationRows(t, f, f.root, req)
	if rows[tt.ID].Status != "other" || len(rows[tt.ID].Entries) != 3 || rows[other.ID].Status != "available" {
		t.Fatalf("expected three distinct entrances: %+v", rows)
	}
	req.Target.AgentID, req.Target.InboundID = "ha", 10001
	if row := authorizationRows(t, f, f.root, req)[tt.ID]; row.Status != "other" || len(row.Entries) != 3 {
		t.Fatalf("HAProxy should resolve the same account: %+v", row)
	}
	req.Target.AgentID, req.Target.InboundID = "gz2", 20002
	if row := authorizationRows(t, f, f.root, req)[tt.ID]; row.Status != "current" {
		t.Fatalf("current legacy entry should take priority: %+v", row)
	}

	req = customerAuthorizationRequest{Target: target, CustomerIDs: []int64{tt.ID, other.ID, other.ID, 99999}}
	req.Target.PriceMode, req.Target.RevenueAmount = "override", &price
	rows = authorizationRows(t, f, f.root, req)
	if rows[tt.ID].Created || rows[tt.ID].Status != "other" || !rows[other.ID].Created || rows[99999].Error == "" {
		t.Fatalf("stale selection must skip TT and preserve partial success: %+v", rows)
	}
	if again := authorizationRows(t, f, f.root, req)[other.ID]; again.Created || again.Status != "current" {
		t.Fatalf("retry duplicated a grant: %+v", again)
	}
	req.AppendEntry = true
	f.request(f.root, http.MethodPost, batchAuthorizationPath, req, http.StatusBadRequest)
	req.CustomerIDs = []int64{tt.ID}
	if row := authorizationRows(t, f, f.root, req)[tt.ID]; !row.Created || row.Status != "current" {
		t.Fatalf("explicit append failed: %+v", row)
	}
	if row := authorizationRows(t, f, f.root, req)[tt.ID]; row.Created || row.Status != "current" {
		t.Fatalf("repeat append was not idempotent: %+v", row)
	}
	after, err := f.s.ListCustomerAssignments(tt.ID)
	if err != nil || len(after) != 4 || !reflect.DeepEqual(before, after[1:]) || after[0].PriceMode != "inherit" || after[0].RevenueAmount != nil || !after[0].Enabled {
		t.Fatalf("append changed pricing or original grants: %+v (%v)", after, err)
	}
}

func TestCustomerAuthorizationIdentityAndUnresolved(t *testing.T) {
	f, target := newAuthorizationFixture(t)
	agents, err := f.s.ListAgents()
	if err != nil {
		t.Fatal(err)
	}
	context := buildForwardedOverviewContext(agents, f.s.ListLatest())
	m := newCustomerAuthorizationMatcher(target, context)
	grant := model.CustomerAssignment{AgentID: "gz1", InboundID: 20001, ClientID: target.ClientID, ClientEmail: target.ClientEmail, Enabled: true}
	for _, tc := range []struct {
		name      string
		agent     string
		inbound   int
		id, email string
		enabled   bool
		want      string
	}{
		{"same ID on another machine", "other", 7, "stable-att", "ATT", true, "available"},
		{"same ID on another inbound", "hk", 8, "stable-att", "ATT", true, "available"},
		{"different ID", "gz1", 20001, "different", "ATT", true, "available"},
		{"different legacy inbound", "hk", 8, "", "ATT", true, "available"},
		{"ambiguous old binding at this entry", "hk", 7, "stale", "ATT", true, "unresolved"},
		{"whole node", "hk", 7, "", "", true, "available"},
		{"disabled other", "gz1", 20001, "stable-att", "ATT", false, "disabled"},
		{"disabled current", "hk", 7, "stable-att", "ATT", false, "disabled"},
		{"broken relay", "broken", 20001, "stable-att", "ATT", true, "unresolved"},
		{"unrelated broken relay", "broken", 20001, "other", "xyz", true, "available"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			item := model.CustomerAssignment{AgentID: tc.agent, InboundID: tc.inbound, ClientID: tc.id, ClientEmail: tc.email, Enabled: tc.enabled}
			if state := m.check([]model.CustomerAssignment{item}); state.Status != tc.want {
				t.Fatalf("got %+v, want %s", state, tc.want)
			}
		})
	}
	disabled := grant
	disabled.AgentID, disabled.InboundID, disabled.Enabled = "hk", 7, false
	if state := m.check([]model.CustomerAssignment{grant, disabled}); state.Status != "disabled" {
		t.Fatalf("disabled current grant must not be overwritten: %+v", state)
	}
	whole := newCustomerAuthorizationMatcher(model.CustomerAssignmentRequest{AgentID: "gz1", InboundID: 20001}, context)
	if state := whole.check([]model.CustomerAssignment{grant}); state.Status != "available" {
		t.Fatalf("specific client should not grant the whole node: %+v", state)
	}
	overview := context.targetOverviewByAgent["hk"]
	overview.Clients = append(overview.Clients, model.XUIClientView{InboundID: 7, ClientID: "another", Email: "att"})
	grant.ClientID = ""
	if state := newCustomerAuthorizationMatcher(target, context).check([]model.CustomerAssignment{grant}); state.Status != "unresolved" {
		t.Fatalf("legacy grant with ambiguous email: %+v", state)
	}
	target.ClientID = ""
	if state := newCustomerAuthorizationMatcher(target, context).check(nil); state.Status != "unresolved" {
		t.Fatalf("ambiguous target must not be offered: %+v", state)
	}
}

func TestCustomerBatchAuthorizationConcurrentDifferentEntrances(t *testing.T) {
	f, target := newAuthorizationFixture(t)
	customer := f.customer(f.root, "parallel-grants", nil)
	handler := f.app.Handler()
	results := make(chan *httptest.ResponseRecorder, 2)
	for _, entry := range []authorizationEntry{{"hk", 7}, {"gz1", 20001}} {
		target.AgentID, target.InboundID = entry.AgentID, entry.InboundID
		body, _ := json.Marshal(customerAuthorizationRequest{Target: target, CustomerIDs: []int64{customer.ID}})
		r := httptest.NewRequest(http.MethodPost, "/api/v1/admin/customers"+batchAuthorizationPath, bytes.NewReader(body))
		r.AddCookie(&http.Cookie{Name: adminSessionCookieName, Value: f.root})
		go func() {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			results <- w
		}()
	}
	var created, skipped int
	for range 2 {
		w := <-results
		var rows []customerAuthorizationRow
		if err := json.Unmarshal(w.Body.Bytes(), &rows); err != nil || w.Code != http.StatusOK || len(rows) != 1 || rows[0].Error != "" {
			t.Fatalf("concurrent request failed: %s", w.Body)
		}
		if rows[0].Created {
			created++
		} else if rows[0].Status == "other" {
			skipped++
		}
	}
	if items, err := f.s.ListCustomerAssignments(customer.ID); created != 1 || skipped != 1 || err != nil || len(items) != 1 {
		t.Fatalf("created=%d skipped=%d rows=%v err=%v", created, skipped, items, err)
	}
}

func TestCustomerBatchAuthorizationScopeAndDisabled(t *testing.T) {
	f, target := newAuthorizationFixture(t)
	target.AgentID = "other"
	owned := f.customer(f.area, "owned", nil)
	hidden := f.customer(f.other, "hidden", nil)
	req := customerAuthorizationRequest{Target: target, Preview: true}
	f.request(f.area, http.MethodPost, batchAuthorizationPath, req, http.StatusForbidden)
	if _, err := testCreateAreaManagerAssignment(f.s, f.manager.ID, model.AreaManagerAssignmentRequest{
		AgentID: "other", InboundID: 7, InboundTag: "in-7", ClientEmail: "ATT",
	}); err != nil {
		t.Fatal(err)
	}
	if rows := authorizationRows(t, f, f.area, req); len(rows) != 1 || rows[owned.ID].Status != "available" {
		t.Fatalf("preview leaked users or ignored area grant: %+v", rows)
	}
	req.Preview, req.CustomerIDs = false, []int64{owned.ID, hidden.ID}
	rows := authorizationRows(t, f, f.area, req)
	if !rows[owned.ID].Created || rows[hidden.ID].Error == "" || rows[hidden.ID].Username != "" {
		t.Fatalf("incorrect owner scope on write: %+v", rows)
	}
	if grants, err := f.s.ListCustomerAssignments(hidden.ID); err != nil || len(grants) != 0 {
		t.Fatalf("unauthorized write: %+v, %v", grants, err)
	}
	req.Target.ClientEmail = "not-granted"
	f.request(f.area, http.MethodPost, batchAuthorizationPath, req, http.StatusForbidden)
	req.Target = target
	req.Target.AgentID = "hk"
	f.request(f.area, http.MethodPost, batchAuthorizationPath, req, http.StatusForbidden)
	enabled := false
	grant, err := f.s.CreateCustomerAssignment(hidden.ID, model.CustomerAssignmentRequest{
		AgentID: "gz1", InboundID: 20001, ClientID: target.ClientID, ClientEmail: target.ClientEmail, Enabled: &enabled,
	})
	if err != nil {
		t.Fatal(err)
	}
	req.CustomerIDs = []int64{hidden.ID}
	for _, appendEntry := range []bool{false, true} {
		req.AppendEntry = appendEntry
		if row := authorizationRows(t, f, f.root, req)[hidden.ID]; row.Created || row.Status != "disabled" {
			t.Fatalf("disabled grant bypassed: %+v", row)
		}
	}
	req.AppendEntry, req.Target.AgentID, req.Target.InboundID = false, "broken", 20001
	if row := authorizationRows(t, f, f.root, req)[hidden.ID]; row.Created || row.Status != "unresolved" || row.Error == "" {
		t.Fatalf("broken target must block new grants: %+v", row)
	}
	if grants, err := f.s.ListCustomerAssignments(hidden.ID); err != nil || len(grants) != 1 || !reflect.DeepEqual(grant, grants[0]) {
		t.Fatalf("disabled grant changed: %+v, %v", grants, err)
	}
}
