package store

import (
	"path/filepath"
	"testing"
	"time"

	"bridge-core/internal/model"
)

func TestCustomerTotalBillingCreatesHistoryAndReplacesNodeCharge(t *testing.T) {
	s, err := NewSQLiteStore(filepath.Join(t.TempDir(), "billing.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.RegisterAgent(model.AgentRegisterRequest{AgentID: "node", AgentName: "Node"}); err != nil {
		t.Fatal(err)
	}
	start := billingDay(time.Now().UTC().AddDate(0, -2, 0))
	billing := &model.CustomerBilling{Mode: "customer_total", Amount: 300, Currency: "CNY", Cycle: "month", StartDate: time.UnixMilli(start).In(model.BeijingLocation).Format(time.DateOnly)}
	customer, err := s.CreateCustomerForOwner(model.CustomerAccountRequest{Username: "total", Password: "password123", Billing: billing}, model.AdminRoleRoot, 1)
	if err != nil {
		t.Fatal(err)
	}
	periodStart := time.UnixMilli(start)
	period := model.ClientServicePeriod{AgentID: "node", AgentName: "Node", InboundID: 1, Email: "total@example.com", StartTime: start, EndTime: periodStart.AddDate(0, 1, 0).UnixMilli(), Cycle: "month", Charges: []model.ClientServiceCharge{{Amount: 99, Currency: "CNY", CustomerID: customer.ID, CustomerName: "total"}}}
	if _, err := s.db.Exec(`INSERT INTO client_service_periods(agent_id,client_key,start_time,end_time,period_json) VALUES(?,?,?,?,?)`, "node", "total", period.StartTime, period.EndTime, mustJSON(period)); err != nil {
		t.Fatal(err)
	}
	got, err := s.ListClientServicePeriods(periodStart, periodStart.AddDate(0, 1, 0))
	if err != nil {
		t.Fatal(err)
	}
	var total, node int
	for _, item := range got {
		for _, charge := range item.Charges {
			if charge.Source == "customer_total" {
				total++
			}
			if charge.Amount == 99 {
				node++
			}
		}
	}
	if total != 1 || node != 0 {
		t.Fatalf("total billing should replace node billing, rows=%#v", got)
	}
	var history int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM customer_billing_periods WHERE customer_id=?`, customer.ID).Scan(&history); err != nil {
		t.Fatal(err)
	}
	if history != 1 {
		t.Fatalf("expected one open historical term, got %d", history)
	}
	updated := &model.CustomerBilling{Mode: "customer_total", Amount: 360, Currency: "CNY", Cycle: "month", StartDate: billing.StartDate}
	if _, err := s.UpdateCustomer(customer.ID, model.CustomerAccountRequest{Billing: updated}); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM customer_billing_periods WHERE customer_id=?`, customer.ID).Scan(&history); err != nil {
		t.Fatal(err)
	}
	if history < 2 {
		t.Fatalf("price change should preserve historical terms, got %d", history)
	}
}

func TestCustomerTotalBillingRejectsInvalidAmount(t *testing.T) {
	s, err := NewSQLiteStore(filepath.Join(t.TempDir(), "billing.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	_, err = s.CreateCustomerForOwner(model.CustomerAccountRequest{Username: "invalid", Password: "password123", Billing: &model.CustomerBilling{Mode: "customer_total", Amount: 0, Currency: "CNY", Cycle: "month"}}, model.AdminRoleRoot, 1)
	if err == nil {
		t.Fatal("expected invalid total amount")
	}
}
