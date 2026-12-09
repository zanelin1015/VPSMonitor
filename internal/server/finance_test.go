package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"bridge-core/internal/model"
	"bridge-core/internal/store"
)

func TestFinanceServicePeriodsRequireRootAndFilterByMonth(t *testing.T) {
	s, err := store.NewSQLiteStore(filepath.Join(t.TempDir(), "finance.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	start := time.Date(2026, time.January, 17, 0, 0, 0, 0, model.BeijingLocation)
	_, err = testRegisterAgent(s, model.AgentRegisterRequest{AgentID: "finance-agent", SeedConfig: model.ManagedAgentConfig{
		Renewal: model.VPSRenewalConfig{ClientBillings: []model.XUIClientBillingConfig{{
			ClientID: "finance-client", Email: "fixture", RevenueAmount: 310, RevenueCurrency: "CNY", RevenueCycle: "month",
			StartTime: start.UnixMilli(), ExpireTime: start.AddDate(0, 1, 0).UnixMilli(),
		}}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.EnsureAdminAccount("finance-admin", "password123"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAreaManager(model.AreaManagerAccountRequest{Username: "finance-area", Password: "password123"}); err != nil {
		t.Fatal(err)
	}
	session := func(username string) string {
		t.Helper()
		user, ok, err := s.AuthenticateAdmin(username, "password123")
		if err != nil || !ok {
			t.Fatalf("authenticate %s: %v", username, err)
		}
		token, _, err := s.CreateAdminSession(user, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	handler := (&App{store: s}).Handler()
	adminToken, areaToken := session("finance-admin"), session("finance-area")
	for _, tc := range []struct {
		name, token, month string
		status, periods    int
	}{
		{"anonymous", "", "2026-01", http.StatusUnauthorized, 0},
		{"area", areaToken, "2026-01", http.StatusForbidden, 0},
		{"overlap", adminToken, "2026-02", http.StatusOK, 1},
		{"after cutoff", adminToken, "2026-03", http.StatusOK, 0},
		{"invalid month", adminToken, "2026-2", http.StatusBadRequest, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/finance/service-periods?month="+tc.month, nil)
			if tc.token != "" {
				req.AddCookie(&http.Cookie{Name: adminSessionCookieName, Value: tc.token})
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != tc.status {
				t.Fatalf("status=%d want=%d body=%s", w.Code, tc.status, w.Body.String())
			}
			if tc.status == http.StatusOK {
				var periods []model.ClientServicePeriod
				if err := json.Unmarshal(w.Body.Bytes(), &periods); err != nil || len(periods) != tc.periods {
					t.Fatalf("expected %d service periods: %+v, %v", tc.periods, periods, err)
				}
			}
		})
	}
}
