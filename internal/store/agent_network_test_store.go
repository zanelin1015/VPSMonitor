package store

import (
	"database/sql"
	"encoding/json"
	"errors"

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

func (s *SQLiteStore) SaveAgentNetworkTest(agentID, kind string, result model.AgentNetworkTest) error {
	raw, err := json.Marshal(result)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`
		INSERT INTO agent_network_tests (agent_id, kind, result_json)
		SELECT agent_id, ?, ? FROM agents WHERE agent_id = ?
		ON CONFLICT(agent_id, kind) DO UPDATE SET result_json = excluded.result_json
	`, kind, string(raw), agentID)
	return err
}
