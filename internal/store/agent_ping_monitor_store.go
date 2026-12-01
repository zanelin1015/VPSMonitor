package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"bridge-core/internal/model"
)

func (s *SQLiteStore) AgentPingMonitorEnabled(agentID string, defaultEnabled bool) (bool, error) {
	var enabled bool
	err := s.db.QueryRow(`SELECT enabled FROM agent_ping_monitor_settings WHERE agent_id = ?`, agentID).Scan(&enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return defaultEnabled, nil
	}
	return enabled, err
}

func (s *SQLiteStore) SetAgentPingMonitorEnabled(agentID string, enabled bool) (bool, error) {
	result, err := s.db.Exec(`
		INSERT INTO agent_ping_monitor_settings (agent_id, enabled)
		SELECT agent_id, ? FROM agents WHERE agent_id = ?
		ON CONFLICT(agent_id) DO UPDATE SET enabled = excluded.enabled
	`, enabled, agentID)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count > 0, err
}

func saveAgentPingSamples(tx *sql.Tx, agentID string, samples []model.AgentPingSample) error {
	for _, sample := range samples {
		raw, err := json.Marshal(sample)
		if err != nil {
			return fmt.Errorf("marshal agent ping sample: %w", err)
		}
		if _, err := tx.Exec(`
			INSERT INTO agent_ping_samples (agent_id, minute, sample_json) VALUES (?, ?, ?)
			ON CONFLICT(agent_id, minute) DO NOTHING
		`, agentID, sample.CollectedAt.Unix()/60, string(raw)); err != nil {
			return fmt.Errorf("save agent ping sample: %w", err)
		}
	}
	return nil
}

func (s *SQLiteStore) ListAgentPingSamples(agentID string, from, to time.Time) ([]model.AgentPingSample, error) {
	rows, err := s.db.Query(`
		SELECT sample_json FROM agent_ping_samples
		WHERE agent_id = ? AND minute >= ? AND minute < ?
		ORDER BY minute
	`, agentID, from.Unix()/60, to.Unix()/60)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	samples := make([]model.AgentPingSample, 0)
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var sample model.AgentPingSample
		if err := json.Unmarshal([]byte(raw), &sample); err != nil {
			return nil, err
		}
		samples = append(samples, sample)
	}
	return samples, rows.Err()
}
