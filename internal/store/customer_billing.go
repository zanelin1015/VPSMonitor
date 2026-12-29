package store

import (
	"database/sql"
	"fmt"
	"math"
	"strings"
	"time"

	"bridge-core/internal/model"
)

type customerTerm struct {
	id, customerID             int64
	name                       string
	start, end, anchor, expiry int64
	cents                      int64
	currency, cycle            string
	enabled, covered           bool
}

const customerTermSelect = `SELECT id,customer_id,customer_name,start_time,end_time,anchor_time,expire_time,
 amount_cents,currency,cycle,enabled,covered_by_area FROM customer_billing_periods`

func readCustomerTerm(row rowScanner) (t customerTerm, err error) {
	err = row.Scan(&t.id, &t.customerID, &t.name, &t.start, &t.end, &t.anchor, &t.expiry, &t.cents, &t.currency, &t.cycle, &t.enabled, &t.covered)
	return
}

func billingDay(now time.Time) int64 {
	d := now.In(model.BeijingLocation)
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, model.BeijingLocation).UnixMilli()
}

func customerDate(ms int64) string {
	if ms == 0 {
		return ""
	}
	return time.UnixMilli(ms).In(model.BeijingLocation).Format(time.DateOnly)
}

func parseCustomerDate(s string, fallback int64) (int64, error) {
	if s == "" {
		return fallback, nil
	}
	d, err := time.ParseInLocation(time.DateOnly, s, model.BeijingLocation)
	if err != nil || d.Year() < 1971 {
		return 0, fmt.Errorf("收费日期无效，请使用 YYYY-MM-DD")
	}
	return d.UnixMilli(), nil
}

func (s *SQLiteStore) CustomerBilling(id int64) (*model.CustomerBilling, error) {
	result, err := s.customerBillings([]int64{id})
	return result[id], err
}

func (s *SQLiteStore) customerBillings(ids []int64) (map[int64]*model.CustomerBilling, error) {
	result := make(map[int64]*model.CustomerBilling)
	if len(ids) == 0 {
		return result, nil
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := s.db.Query(customerTermSelect+" WHERE end_time=0 AND customer_id IN ("+strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")+")", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		t, err := readCustomerTerm(rows)
		if err != nil {
			return nil, err
		}
		result[t.customerID] = &model.CustomerBilling{Mode: "customer_total", Amount: float64(t.cents) / 100, Currency: t.currency, Cycle: t.cycle, StartDate: customerDate(t.anchor), ExpireDate: customerDate(t.expiry)}
	}
	return result, rows.Err()
}

// Same-day edits replace only today's revision. Earlier days keep their original price.
func closeCustomerBilling(tx *sql.Tx, id, day int64) error {
	if _, err := tx.Exec(`DELETE FROM customer_billing_periods WHERE customer_id=? AND end_time=0 AND start_time=?`, id, day); err != nil {
		return err
	}
	_, err := tx.Exec(`UPDATE customer_billing_periods SET end_time=? WHERE customer_id=? AND end_time=0`, day, id)
	return err
}

func saveCustomerBilling(tx *sql.Tx, id int64, req *model.CustomerBilling, now time.Time) error {
	today := billingDay(now)
	old, err := readCustomerTerm(tx.QueryRow(customerTermSelect+" WHERE customer_id=? AND end_time=0", id))
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	if req == nil && old.id == 0 {
		return nil
	}
	if req != nil && req.Mode == "assignment" {
		if old.id == 0 {
			return nil
		}
		return closeCustomerBilling(tx, id, today)
	}
	next := old
	if req != nil {
		if req.Mode != "customer_total" {
			return fmt.Errorf("请选择按节点或按账号总额收费")
		}
		if _, err := model.BillingCycleMonths(req.Cycle); err != nil {
			return err
		}
		if req.Currency != "CNY" && req.Currency != "USDT" {
			return fmt.Errorf("收费币种必须为 CNY 或 USDT")
		}
		cents := math.Round(req.Amount * 100)
		if math.IsNaN(cents) || cents < 1 || cents > 99999999999 || math.Abs(req.Amount*100-cents) > 0.0001 {
			return fmt.Errorf("账号总额须大于零，最多保留两位小数")
		}
		next.cents, next.currency, next.cycle = int64(cents), req.Currency, req.Cycle
		next.expiry, err = parseCustomerDate(req.ExpireDate, 0)
		if err != nil {
			return err
		}
		if old.id == 0 {
			next.anchor, err = parseCustomerDate(req.StartDate, today)
			if err != nil {
				return err
			}
			if next.anchor > today {
				return fmt.Errorf("起收日不能晚于今天")
			}
			var lastEnd int64
			if err := tx.QueryRow("SELECT COALESCE(MAX(end_time),0) FROM customer_billing_periods WHERE customer_id=?", id).Scan(&lastEnd); err != nil {
				return err
			}
			if next.anchor < lastEnd {
				return ErrServicePeriodOverlap
			}
		} else if req.StartDate != "" && req.StartDate != customerDate(old.anchor) {
			return fmt.Errorf("已生效的起收日不可修改，请刷新账号信息")
		}
		if next.expiry != 0 && (next.expiry <= next.anchor || (next.expiry < today && old.expiry != next.expiry)) {
			return fmt.Errorf("到期日必须晚于起收日且不能提前到过去")
		}
	}
	if err := tx.QueryRow(`SELECT COALESCE(NULLIF(c.display_name,''),c.username),c.enabled,
 COALESCE(am.enabled=1 AND am.billing_enabled=1 AND am.revenue_amount>0,0)
 FROM customer_accounts c LEFT JOIN area_manager_accounts am ON c.owner_type='area_manager' AND am.id=c.owner_id
 WHERE c.id=?`, id).Scan(&next.name, &next.enabled, &next.covered); err != nil {
		return err
	}
	if old == next {
		return nil
	}
	next.start = today
	if old.id == 0 {
		next.start = next.anchor
	}
	// A renewal after a lapse starts today. Extending an active term keeps its anniversary.
	if old.expiry > 0 && old.expiry < today && next.expiry != old.expiry {
		next.anchor = today
	}
	if err := closeCustomerBilling(tx, id, today); err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO customer_billing_periods(customer_id,customer_name,start_time,anchor_time,expire_time,
 amount_cents,currency,cycle,enabled,covered_by_area) VALUES(?,?,?,?,?,?,?,?,?,?)`, id, next.name, next.start, next.anchor, next.expiry, next.cents, next.currency, next.cycle, next.enabled, next.covered)
	return err
}

func refreshAreaCustomerBilling(tx *sql.Tx, areaID int64, now time.Time) error {
	rows, err := tx.Query(`SELECT c.id FROM customer_accounts c JOIN customer_billing_periods b ON b.customer_id=c.id
 WHERE c.owner_type='area_manager' AND c.owner_id=? AND b.end_time=0`, areaID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		if err := saveCustomerBilling(tx, id, nil, now); err != nil {
			return err
		}
	}
	return nil
}

func (s *SQLiteStore) RefreshAreaManagerCustomerBilling(areaID int64) error {
	if areaID <= 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := refreshAreaCustomerBilling(tx, areaID, time.Now().UTC()); err != nil {
		return err
	}
	return tx.Commit()
}

func customerBillingTerms(s *SQLiteStore, start, end time.Time) ([]customerTerm, error) {
	rows, err := s.db.Query(customerTermSelect+` WHERE start_time < ? AND (end_time = 0 OR end_time > ?) ORDER BY start_time,id`, end.UnixMilli(), start.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	terms := make([]customerTerm, 0)
	for rows.Next() {
		term, err := readCustomerTerm(rows)
		if err != nil {
			return nil, err
		}
		if !term.enabled || term.covered {
			continue
		}
		if term.expiry > 0 && term.expiry <= term.start {
			continue
		}
		terms = append(terms, term)
	}
	return terms, rows.Err()
}

func customerTermPeriods(term customerTerm, start, end time.Time) []model.ClientServicePeriod {
	months, err := model.BillingCycleMonths(term.cycle)
	if err != nil {
		return nil
	}
	termEnd := end.UnixMilli()
	if term.end > 0 && term.end < termEnd {
		termEnd = term.end
	}
	if term.expiry > 0 && term.expiry < termEnd {
		termEnd = term.expiry
	}
	if termEnd <= term.start {
		return nil
	}
	cursor := term.start
	// A revised price keeps the original anniversary. The first interval may
	// therefore be shorter than a full cycle and is prorated by the dashboard.
	next := model.ClientBillingCycleBoundary(time.UnixMilli(term.anchor), months).UnixMilli()
	for next <= cursor {
		next = model.ClientBillingCycleBoundary(time.UnixMilli(next), months).UnixMilli()
	}
	index := int64(0)
	periods := make([]model.ClientServicePeriod, 0)
	for next > cursor && cursor < termEnd {
		periodEnd := next
		if periodEnd > termEnd {
			periodEnd = termEnd
		}
		if periodEnd > start.UnixMilli() && cursor < end.UnixMilli() {
			periods = append(periods, model.ClientServicePeriod{
				ID: -(term.id*1_000_000 + index), Source: "customer_total",
				AgentName: "Customer 总额", InboundTag: "Customer 总费用",
				StartTime: cursor, EndTime: periodEnd, Cycle: term.cycle,
				Charges: []model.ClientServiceCharge{{Source: "customer_total", Amount: float64(term.cents) / 100, Currency: term.currency, CustomerID: term.customerID, CustomerName: term.name}},
			})
			index++
		}
		cursor, next = periodEnd, model.ClientBillingCycleBoundary(time.UnixMilli(periodEnd), months).UnixMilli()
		if next <= cursor {
			break
		}
	}
	return periods
}
