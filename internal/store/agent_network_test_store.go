package store

import (
	"database/sql"
	"encoding/json"
	"errors"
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

func (s *SQLiteStore) ClaimAgentRouteCheck(agentID string, result model.AgentNetworkTest) (bool, error) {
	raw, err := json.Marshal(result)
	if err != nil {
		return false, err
	}
	write, err := s.db.Exec(`
		INSERT INTO agent_network_tests (agent_id, kind, result_json)
		SELECT agent_id, 'route', ? FROM agents WHERE agent_id = ?
		ON CONFLICT(agent_id, kind) DO NOTHING
	`, string(raw), agentID)
	if err != nil {
		return false, err
	}
	count, err := write.RowsAffected()
	return count == 1, err
}

func (s *SQLiteStore) FinishAgentRouteCheck(agentID string, result model.AgentNetworkTest, lines []string) (bool, error) {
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
		WHERE agent_id = ? AND kind = 'route'
		AND json_extract(result_json, '$.started_at') = json_extract(?, '$.started_at')
		AND COALESCE(json_extract(result_json, '$.outcome'), '') = ''
	`, string(raw), agentID, string(raw))
	if err != nil {
		return false, err
	}
	if count, err := write.RowsAffected(); err != nil || count == 0 {
		return false, err
	}
	if len(lines) > 0 {
		record, found, err := s.loadAgentTx(tx, agentID)
		if err != nil {
			return false, err
		}
		if found && !record.Config.HasRecordedNetworkLines() && !record.Config.SkipsPublicNetworkChecks() {
			before := record.Config
			classification := model.AgentClassification{}
			if before.Entry.Classification != nil {
				classification = *before.Entry.Classification
			}
			classification.NetworkLines = lines
			record.Config.Entry.Classification = &classification
			if _, err := tx.Exec(`
				UPDATE agents SET entry_config_json = json_set(entry_config_json, '$.classification', json(?)), updated_at = ?
				WHERE agent_id = ?
			`, mustJSON(classification), time.Now().UTC().Format(time.RFC3339Nano), agentID); err != nil {
				return false, err
			}
			if err := insertReplacementConfigAuditTx(tx, agentID, "system:route-check", before, record.Config); err != nil {
				return false, err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}
