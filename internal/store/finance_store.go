package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"bridge-core/internal/model"
)

var ErrServicePeriodOverlap = errors.New("服务期与已有收费记录重叠，请确认本期开始和到期时间")

func serviceBillingKey(b model.XUIClientBillingConfig) string {
	if b.ClientID != "" {
		return "id:" + strings.ToLower(b.ClientID)
	}
	return fmt.Sprintf("%d\x00%s\x00%s", b.InboundID, strings.ToLower(b.InboundTag), strings.ToLower(b.Email))
}

func billingPeriod(b model.XUIClientBillingConfig) (int64, int64, bool) {
	start, end := b.StartTime, b.ExpireTime
	if start > 0 && start < 1_000_000_000_000 {
		start *= 1000
	}
	if end > 0 && end < 1_000_000_000_000 {
		end *= 1000
	}
	months, err := model.BillingCycleMonths(b.RevenueCycle)
	if err != nil {
		return 0, 0, false
	}
	if start == 0 && end > 0 {
		start = model.ClientBillingCycleBoundary(time.UnixMilli(end), -months).UnixMilli()
	}
	if end == 0 && start > 0 {
		end = model.ClientBillingCycleBoundary(time.UnixMilli(start), months).UnixMilli()
	}
	return start, end, start > 0 && end > start && (b.ClientID != "" || b.Email != "")
}

func servicePeriodCharges(tx *sql.Tx, agentID string, billing model.XUIClientBillingConfig) ([]model.ClientServiceCharge, error) {
	rows, err := tx.Query(`
		SELECT c.id, COALESCE(NULLIF(c.display_name, ''), c.username), ca.price_mode, ca.revenue_amount, ca.revenue_currency, ca.revenue_cycle,
		       COALESCE(am.enabled = 1 AND am.billing_enabled = 1 AND am.revenue_amount > 0, 0)
		FROM customer_assignments ca
		JOIN customer_accounts c ON c.id = ca.customer_id AND c.enabled = 1
		LEFT JOIN area_manager_accounts am ON c.owner_type = 'area_manager' AND c.owner_id = am.id
		WHERE ca.agent_id = ? AND ca.enabled = 1 AND (
		  (? <> '' AND ca.client_id <> '' AND lower(ca.client_id) = lower(?)) OR
		  ((? = '' OR ca.client_id = '') AND lower(ca.client_email) = lower(?) AND
		    ((ca.inbound_id > 0 AND ? > 0 AND ca.inbound_id = ?) OR
		     ((ca.inbound_id <= 0 OR ? <= 0) AND lower(ca.inbound_tag) = lower(?)))))
		ORDER BY ca.id`, agentID, billing.ClientID, billing.ClientID, billing.ClientID, billing.Email,
		billing.InboundID, billing.InboundID, billing.InboundID, billing.InboundTag)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	charges := make([]model.ClientServiceCharge, 0)
	base := model.ClientServiceCharge{Amount: billing.RevenueAmount, Currency: billing.RevenueCurrency}
	matched, covered := 0, 0
	hasOverride := false
	for rows.Next() {
		var charge model.ClientServiceCharge
		var mode, priceCycle string
		var amount sql.NullFloat64
		var coveredByArea bool
		if err := rows.Scan(&charge.CustomerID, &charge.CustomerName, &mode, &amount, &charge.Currency, &priceCycle, &coveredByArea); err != nil {
			return nil, err
		}
		matched++
		if coveredByArea {
			covered++
		}
		if matched == 1 {
			base.CustomerID, base.CustomerName = charge.CustomerID, charge.CustomerName
		} else {
			base.CustomerID, base.CustomerName = 0, "重复授权"
		}
		if mode == "override" && amount.Valid {
			hasOverride = true
			if amount.Float64 > 0 {
				charge.Override = true
				charge.Amount = amount.Float64
				// An override's price can use a different cycle than the
				// saved client term. Snapshot the equivalent charge for this term.
				priceMonths, priceErr := model.BillingCycleMonths(priceCycle)
				termMonths, termErr := model.BillingCycleMonths(billing.RevenueCycle)
				if priceErr == nil && termErr == nil && priceMonths != termMonths {
					charge.PriceAmount, charge.PriceCycle = charge.Amount, priceCycle
					charge.Amount = math.Round(charge.Amount*float64(termMonths)*100/float64(priceMonths)) / 100
				}
				charges = append(charges, charge)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if matched > 0 && matched == covered {
		return charges[:0], nil
	}
	if !hasOverride && base.Amount > 0 {
		charges = append(charges, base)
	}
	return charges, nil
}

func writeServicePeriod(tx *sql.Tx, agentID string, b model.XUIClientBillingConfig, seed bool) error {
	start, end, valid := billingPeriod(b)
	if !valid {
		return nil
	}
	key := serviceBillingKey(b)
	if seed {
		var overlaps bool
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM client_service_periods WHERE agent_id = ? AND client_key = ? AND start_time < ? AND end_time > ?)`,
			agentID, key, end, start).Scan(&overlaps); err != nil || overlaps {
			return err
		}
	} else {
		var overlaps bool
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM client_service_periods WHERE agent_id = ? AND client_key = ? AND start_time <> ? AND start_time < ? AND end_time > ?)`,
			agentID, key, start, end, start).Scan(&overlaps); err != nil {
			return err
		}
		if overlaps {
			return ErrServicePeriodOverlap
		}
	}
	period := model.ClientServicePeriod{AgentID: agentID, ClientID: b.ClientID, InboundID: b.InboundID, InboundTag: b.InboundTag,
		Email: b.Email, StartTime: start, EndTime: end, Cycle: b.RevenueCycle}
	var tags string
	if err := tx.QueryRow(`SELECT agent_name, agent_tags_json FROM agents WHERE agent_id = ?`, agentID).Scan(&period.AgentName, &tags); err != nil {
		return err
	}
	_ = json.Unmarshal([]byte(tags), &period.AgentTags)
	charges, err := servicePeriodCharges(tx, agentID, b)
	if err != nil {
		return err
	}
	period.Charges = charges
	_, err = tx.Exec(`INSERT INTO client_service_periods(agent_id, client_key, start_time, end_time, period_json) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(agent_id, client_key, start_time) DO UPDATE SET end_time = excluded.end_time, period_json = excluded.period_json`,
		agentID, key, start, end, mustJSON(period))
	return err
}

func recordServicePeriodChange(tx *sql.Tx, agentID string, before, after model.XUIClientBillingConfig) error {
	oldStart, oldEnd, oldValid := billingPeriod(before)
	newStart, newEnd, newValid := billingPeriod(after)
	if oldValid {
		if err := writeServicePeriod(tx, agentID, before, true); err != nil {
			return err
		}
	}
	if !newValid {
		return nil
	}
	oldKey, newKey := serviceBillingKey(before), serviceBillingKey(after)
	if oldValid && oldKey != newKey && before.ClientID == "" && after.ClientID != "" {
		if _, err := tx.Exec(`UPDATE client_service_periods SET client_key = ? WHERE agent_id = ? AND client_key = ?`, newKey, agentID, oldKey); err != nil {
			return err
		}
		oldKey = newKey
	}
	if oldValid && oldKey == newKey && oldStart == newStart && oldEnd == newEnd && before.RevenueAmount == after.RevenueAmount &&
		before.RevenueCurrency == after.RevenueCurrency && before.RevenueCycle == after.RevenueCycle {
		return nil
	}
	// A start at or after the old cutoff is a new term. Changes within the
	// old term correct its record. Both operations share the config transaction.
	if oldValid && oldKey == newKey && newStart != oldStart && newStart < oldEnd {
		var alreadyRecorded bool
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM client_service_periods WHERE agent_id = ? AND client_key = ? AND start_time = ?)`,
			agentID, newKey, newStart).Scan(&alreadyRecorded); err != nil {
			return err
		}
		if alreadyRecorded {
			return ErrServicePeriodOverlap
		}
		if _, err := tx.Exec(`DELETE FROM client_service_periods WHERE agent_id = ? AND client_key = ? AND start_time = ?`, agentID, newKey, oldStart); err != nil {
			return err
		}
	}
	return writeServicePeriod(tx, agentID, after, false)
}

func recordServicePeriods(tx *sql.Tx, agentID string, before, after []model.XUIClientBillingConfig) error {
	for _, billing := range after {
		var previous model.XUIClientBillingConfig
		for _, old := range before {
			if serviceBillingKey(old) == serviceBillingKey(billing) || (old.ClientID == "" && old.InboundID == billing.InboundID && old.InboundTag == billing.InboundTag && old.Email == billing.Email) {
				previous = old
				break
			}
		}
		if err := recordServicePeriodChange(tx, agentID, previous, billing); err != nil {
			return err
		}
	}
	return nil
}

func (s *SQLiteStore) seedClientServicePeriods() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.Exec(`INSERT OR IGNORE INTO app_settings(key, value_json, updated_at) VALUES ('client_service_periods_seeded', 'true', ?)`, time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil || count == 0 {
		return err
	}
	rows, err := tx.Query(`SELECT agent_id, renewal_config_json FROM agents WHERE json_valid(renewal_config_json) AND json_array_length(renewal_config_json, '$.client_billings') > 0`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var agentID, raw string
		if err := rows.Scan(&agentID, &raw); err != nil {
			return err
		}
		var renewal model.VPSRenewalConfig
		if err := json.Unmarshal([]byte(raw), &renewal); err != nil {
			return err
		}
		for _, billing := range normalizeClientBillings(renewal.ClientBillings) {
			if err := writeServicePeriod(tx, agentID, billing, true); err != nil {
				return err
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLiteStore) ListClientServicePeriods(start, end time.Time) ([]model.ClientServicePeriod, error) {
	rows, err := s.db.Query(`SELECT id, period_json FROM client_service_periods WHERE start_time < ? AND end_time > ? ORDER BY start_time, id`, end.UnixMilli(), start.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	periods := make([]model.ClientServicePeriod, 0)
	for rows.Next() {
		var id int64
		var raw string
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		var period model.ClientServicePeriod
		if err := json.Unmarshal([]byte(raw), &period); err != nil {
			return nil, err
		}
		period.ID = id
		periods = append(periods, s.splitCustomerTotalPeriods(period)...)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	totalPeriods, err := s.listCustomerTotalServicePeriods(start, end)
	if err != nil {
		return nil, err
	}
	periods = append(periods, totalPeriods...)
	sort.SliceStable(periods, func(i, j int) bool {
		if periods[i].StartTime == periods[j].StartTime {
			return periods[i].ID < periods[j].ID
		}
		return periods[i].StartTime < periods[j].StartTime
	})
	return periods, nil
}

func (s *SQLiteStore) splitCustomerTotalPeriods(period model.ClientServicePeriod) []model.ClientServicePeriod {
	if len(period.Charges) == 0 || period.EndTime <= period.StartTime {
		return nil
	}
	terms, err := customerBillingTerms(s, time.UnixMilli(period.StartTime), time.UnixMilli(period.EndTime))
	if err != nil || len(terms) == 0 {
		return []model.ClientServicePeriod{period}
	}
	boundaries := []int64{period.StartTime, period.EndTime}
	for _, term := range terms {
		if term.start > period.StartTime && term.start < period.EndTime {
			boundaries = append(boundaries, term.start)
		}
		if term.end > period.StartTime && term.end < period.EndTime {
			boundaries = append(boundaries, term.end)
		}
	}
	sort.Slice(boundaries, func(i, j int) bool { return boundaries[i] < boundaries[j] })
	unique := boundaries[:0]
	for _, boundary := range boundaries {
		if len(unique) == 0 || unique[len(unique)-1] != boundary {
			unique = append(unique, boundary)
		}
	}
	termsForCustomer := make(map[int64][]customerTerm)
	for _, term := range terms {
		termsForCustomer[term.customerID] = append(termsForCustomer[term.customerID], term)
	}
	fragments := make([]model.ClientServicePeriod, 0, len(unique)-1)
	originalDuration := float64(period.EndTime - period.StartTime)
	for index := 0; index+1 < len(unique); index++ {
		from, until := unique[index], unique[index+1]
		charges := make([]model.ClientServiceCharge, 0, len(period.Charges))
		ratio := float64(until-from) / originalDuration
		for _, charge := range period.Charges {
			activeTotal := false
			for _, term := range termsForCustomer[charge.CustomerID] {
				if term.start < until && (term.end == 0 || term.end > from) {
					activeTotal = true
					break
				}
			}
			if activeTotal {
				continue
			}
			charge.Amount = math.Round(charge.Amount*ratio*100) / 100
			charges = append(charges, charge)
		}
		if len(charges) == 0 {
			continue
		}
		fragment := period
		fragment.ID = period.ID*1_000 + int64(index)
		fragment.StartTime, fragment.EndTime, fragment.Charges = from, until, charges
		fragments = append(fragments, fragment)
	}
	return fragments
}

func (s *SQLiteStore) listCustomerTotalServicePeriods(start, end time.Time) ([]model.ClientServicePeriod, error) {
	terms, err := customerBillingTerms(s, start, end)
	if err != nil {
		return nil, err
	}
	periods := make([]model.ClientServicePeriod, 0)
	for _, term := range terms {
		periods = append(periods, customerTermPeriods(term, start, end)...)
	}
	return periods, nil
}
