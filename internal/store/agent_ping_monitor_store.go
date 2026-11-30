package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"bridge-core/internal/model"
)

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
