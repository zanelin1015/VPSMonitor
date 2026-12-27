package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"bridge-core/internal/model"
	"bridge-core/internal/store"
)

func TestCustomerAssignmentPricingDoesNotMutateSharedClientBilling(t *testing.T) {
	s, err := store.NewSQLiteStore(filepath.Join(t.TempDir(), "bridge.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.EnsureAdminAccount("admin", "password123"); err != nil {
		t.Fatal(err)
	}
	user, ok, err := s.AuthenticateAdmin("admin", "password123")
	if err != nil || !ok {
		t.Fatalf("authenticate: ok=%v err=%v", ok, err)
	}
	token, _, err := s.CreateAdminSession(user, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := testRegisterAgent(s, model.AgentRegisterRequest{AgentID: "shared-agent", AgentName: "Shared"}); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := s.GetAgentConfig("shared-agent")
	if err != nil {
		t.Fatal(err)
	}
	cfg.Renewal.ClientBillings = []model.XUIClientBillingConfig{{InboundID: 7, Email: "shared@example.com", TrafficMultiplier: 2, RevenueAmount: 99, RevenueCurrency: "CNY", RevenueCycle: "month"}}
	if _, err := testUpdateAgentConfig(s, "shared-agent", cfg); err != nil {
		t.Fatal(err)
	}
	before, _, err := s.GetAgentConfig("shared-agent")
	if err != nil {
		t.Fatal(err)
	}
	customer, err := testCreateCustomer(s, model.CustomerAccountRequest{Username: "buyer", Password: "password123"})
	if err != nil {
		t.Fatal(err)
	}
	app := &App{store: s}
	baseURL := "https://monitor.example/api/v1/admin/customers/" + strconv.FormatInt(customer.ID, 10) + "/assignments"
	request := func(method, url, body string) model.CustomerAssignment {
		t.Helper()
		req := httptest.NewRequest(method, url, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: adminSessionCookieName, Value: token})
		rec := httptest.NewRecorder()
		app.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s assignment: %d %s", method, rec.Code, rec.Body.String())
		}
		var assignment model.CustomerAssignment
		if err := json.Unmarshal(rec.Body.Bytes(), &assignment); err != nil {
			t.Fatal(err)
		}
		after, _, err := s.GetAgentConfig("shared-agent")
		if err != nil || !reflect.DeepEqual(before, after) {
			t.Fatalf("customer assignment changed shared client config: err=%v before=%#v after=%#v", err, before, after)
		}
		return assignment
	}
	// Old callers may still send pricing and multiplier without an explicit price mode.
	legacyBody := `{"agent_id":"shared-agent","inbound_id":7,"client_email":"shared@example.com","revenue_amount":188,"traffic_multiplier":8}`
	assignment := request(http.MethodPost, baseURL, legacyBody)
	if assignment.PriceMode != "inherit" || assignment.RevenueAmount != nil {
		t.Fatalf("legacy assignment should inherit pricing: %#v", assignment)
	}
	url := baseURL + "/" + strconv.FormatInt(assignment.ID, 10)
	request(http.MethodPut, url, legacyBody)
	override := request(http.MethodPut, url, `{"agent_id":"shared-agent","inbound_id":7,"client_email":"shared@example.com","price_mode":"override","revenue_amount":188,"revenue_currency":"USDT","revenue_cycle":"quarter"}`)
	if override.PriceMode != "override" || override.RevenueAmount == nil || *override.RevenueAmount != 188 || override.RevenueCurrency != "USDT" {
		t.Fatalf("customer-specific price should remain supported: %#v", override)
	}
}

func TestAdminCustomerSubscriptionURLIsScopedToVisibleCustomers(t *testing.T) {
	f := newCustomerOwnerFixture(t)
	f.app.realtime = newRealtimeHub()
	customer := f.customer(f.area, "area-subscription", nil)
	rootCustomer := f.customer(f.root, "root-subscription", nil)
	path := func(id int64) string { return "/" + strconv.FormatInt(id, 10) + "/subscription" }
	f.request(f.area, http.MethodGet, path(rootCustomer.ID), nil, http.StatusNotFound)
	f.request(f.other, http.MethodGet, path(customer.ID), nil, http.StatusNotFound)
	f.request(f.root, http.MethodGet, path(rootCustomer.ID), nil, http.StatusOK)

	session, _, err := f.s.CreateCustomerSession(customer.ID, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	access := &http.Cookie{Name: customerSessionCookieName, Value: session}
	urls := func(w *httptest.ResponseRecorder) model.CustomerSubscriptionURLResponse {
		t.Helper()
		var response model.CustomerSubscriptionURLResponse
		if w.Code != http.StatusOK {
			t.Fatalf("subscription response status %d", w.Code)
		}
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		for _, address := range []string{response.ClashSubscriptionURL, response.MihomoSubscriptionURL} {
			if !strings.HasPrefix(address, "https://monitor.example/api/v1/customer/subscription/") || strings.Contains(address, "?") {
				t.Fatal("expected a fixed subscription URL without query parameters")
			}
		}
		return response
	}
	checkExports := func(want model.CustomerSubscriptionURLResponse) {
		t.Helper()
		for _, admin := range []string{f.root, f.area} {
			for _, query := range []string{"", "?assignments=1,2"} {
				got := urls(f.request(admin, http.MethodGet, path(customer.ID)+query, nil, http.StatusOK))
				if got != want {
					t.Fatal("admin export must match the current customer subscription")
				}
			}
		}
	}
	original := urls(customerAuthRequest(f.app, http.MethodGet, "/api/v1/customer/overview", "", access))
	checkExports(original)
	refreshed := urls(customerAuthRequest(f.app, http.MethodPost, "/api/v1/customer/subscription/refresh", "", access))
	if refreshed == original {
		t.Fatal("refresh must rotate the subscription token")
	}
	checkExports(refreshed)
}

func TestReconcileCustomerAssignmentUsesStableClientIDBeforeLegacyEmail(t *testing.T) {
	clients := []model.XUIClientView{{
		ClientID:   "client-uuid-current",
		InboundID:  7,
		InboundTag: "entry-hk",
		Email:      "actual@example.com",
		Comment:    "Claudia",
	}}

	client, status, _ := reconcileCustomerAssignment(model.CustomerAssignment{
		InboundID:   7,
		InboundTag:  "entry-hk",
		ClientID:    "client-uuid-current",
		ClientEmail: "stale@example.com",
	}, clients)
	if status != "matched" || client == nil || client.Email != "actual@example.com" {
		t.Fatalf("stable id should win over stale email: status=%s client=%#v", status, client)
	}

	client, status, _ = reconcileCustomerAssignment(model.CustomerAssignment{
		InboundID:   7,
		InboundTag:  "entry-hk",
		ClientEmail: "actual@example.com",
	}, clients)
	if status != "legacy" || client == nil {
		t.Fatalf("legacy email-only assignment should be reported as upgradeable: status=%s client=%#v", status, client)
	}

	client, status, _ = reconcileCustomerAssignment(model.CustomerAssignment{
		InboundID:        7,
		InboundTag:       "entry-hk",
		ClientEmail:      "Claudia",
		PublicClientName: "HK Claudia",
	}, clients)
	if status != "mismatch" || client == nil {
		t.Fatalf("comment-based assignment should be flagged for repair: status=%s client=%#v", status, client)
	}
}
