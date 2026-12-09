package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"bridge-core/internal/model"
)

func (s *SQLiteStore) GetAgentNetworkTest(agentID, kind string) (*model.AgentNetworkTest, error) {
	var raw string
	err := s.db.QueryRow(`SELECT result_json FROM agent_network_tests WHERE agent_id = ? AND kind = ?`, agentID, kind).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var result model.AgentNetworkTest
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (s *SQLiteStore) ClaimAgentRouteRetry(agentID string, previous model.AgentNetworkTest, startedAt time.Time) (bool, error) {
	if previous.CompletedAt == nil {
		return false, nil
	}
	previousRetry := ""
	if previous.RetryStartedAt != nil {
		previousRetry = previous.RetryStartedAt.Format(time.RFC3339Nano)
	}
	write, err := s.db.Exec(`
		UPDATE agent_network_tests
		SET result_json = json_set(result_json, '$.retry_started_at', ?)
		WHERE agent_id = ? AND kind = ?
		AND json_extract(result_json, '$.started_at') = ?
		AND json_extract(result_json, '$.completed_at') = ?
		AND COALESCE(json_extract(result_json, '$.retry_started_at'), '') = ?
	`, startedAt.Format(time.RFC3339Nano), agentID, model.AgentRouteTestKind(previous.IPVersion), previous.StartedAt.Format(time.RFC3339Nano),
		previous.CompletedAt.Format(time.RFC3339Nano), previousRetry)
	if err != nil {
		return false, err
	}
	count, err := write.RowsAffected()
	return count == 1, err
}

func (s *SQLiteStore) ListCompletedAgentRouteChecks() (map[string][]model.AgentNetworkTest, error) {
	rows, err := s.db.Query(`SELECT agent_id, result_json FROM agent_network_tests WHERE kind IN ('route', 'route6') ORDER BY kind`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	results := make(map[string][]model.AgentNetworkTest)
	for rows.Next() {
		var agentID, raw string
		if err := rows.Scan(&agentID, &raw); err != nil {
			return nil, err
		}
		var run model.AgentNetworkTest
		if err := json.Unmarshal([]byte(raw), &run); err != nil {
			return nil, err
		}
		if run.CompletedAt != nil {
			results[agentID] = append(results[agentID], run)
		}
	}
	return results, rows.Err()
}

func (s *SQLiteStore) ClaimAgentRouteCheck(agentID string, result model.AgentNetworkTest) (bool, error) {
	raw, err := json.Marshal(result)
	if err != nil {
		return false, err
	}
	write, err := s.db.Exec(`
		INSERT INTO agent_network_tests (agent_id, kind, result_json)
		SELECT agent_id, ?, ? FROM agents WHERE agent_id = ?
		ON CONFLICT(agent_id, kind) DO NOTHING
	`, model.AgentRouteTestKind(result.IPVersion), string(raw), agentID)
	if err != nil {
		return false, err
	}
	count, err := write.RowsAffected()
	return count == 1, err
}

// FinishAgentRouteCheck saves the attempt and reports whether the Client still
// qualifies for classification and notifications.
func (s *SQLiteStore) FinishAgentRouteCheck(agentID string, result model.AgentNetworkTest, lines []string) (bool, error) {
	var retryStartedAt any
	isRetry := result.RetryStartedAt != nil
	if isRetry {
		retryStartedAt = result.RetryStartedAt.Format(time.RFC3339Nano)
		result.RetryStartedAt = nil
	}
	raw, err := json.Marshal(result)
	if err != nil {
		return false, err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	write, err := tx.Exec(`
		UPDATE agent_network_tests SET result_json = ?
		WHERE agent_id = ? AND kind = ?
		AND json_extract(result_json, '$.started_at') = json_extract(?, '$.started_at')
		AND CASE WHEN ? IS NULL THEN
			json_extract(result_json, '$.retry_started_at') IS NULL
			AND COALESCE(json_extract(result_json, '$.outcome'), '') = ''
		ELSE json_extract(result_json, '$.retry_started_at') = ? END
	`, string(raw), agentID, model.AgentRouteTestKind(result.IPVersion), string(raw), retryStartedAt, retryStartedAt)
	if err != nil {
		return false, err
	}
	if count, err := write.RowsAffected(); err != nil || count == 0 {
		return false, err
	}
	record, found, err := s.loadAgentTx(tx, agentID)
	if err != nil {
		return false, err
	}
	reportResult := found && ((!isRetry && result.IPVersion != 6 && record.Config.NeedsRouteCheck()) ||
		((isRetry || result.IPVersion == 6) && record.Config.AllowsRouteRetry()))
	// IPv6 recognition is shown with its route results. The shared classification
	// remains the source of the original IPv4 tags and manually assigned lines.
	if reportResult && result.IPVersion != 6 && len(lines) > 0 && !slices.Equal(record.Config.Entry.Classification.NetworkLines, lines) {
		before := record.Config
		classification := *before.Entry.Classification
		classification.NetworkLines = lines
		record.Config.Entry.Classification = &classification
		if _, err := tx.Exec(`
			UPDATE agents SET entry_config_json = json_set(entry_config_json, '$.classification', json(?)), updated_at = ?
			WHERE agent_id = ?
		`, mustJSON(classification), time.Now().UTC().Format(time.RFC3339Nano), agentID); err != nil {
			return false, err
		}
		auditActor := "system:route-check"
		if isRetry {
			auditActor = "system:route-retry"
		}
		if err := insertReplacementConfigAuditTx(tx, agentID, auditActor, before, record.Config); err != nil {
			return false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return reportResult, nil
}
