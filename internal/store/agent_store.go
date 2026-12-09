package store

import (
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"bridge-core/internal/config"
	"bridge-core/internal/model"
)

var ErrAgentRegistrationUnauthorized = errors.New("existing agent registration requires its agent token")

func (s *SQLiteStore) SeedAgents(agents []config.ServerAgentAuth) error {
	for _, agent := range agents {
		if agent.ID == "" {
			continue
		}
		xuiJSON, err := s.storedXUIConfigJSON(config.XUIConfig{})
		if err != nil {
			return err
		}
		sortOrder, err := s.nextAgentSortOrder()
		if err != nil {
			return err
		}
		now := time.Now().UTC().Format(time.RFC3339Nano)
		_, err = s.db.Exec(`
			INSERT INTO agents (
				agent_id, agent_name, sort_order, agent_tags_json, agent_token, hostname, public_ipv4, public_ipv6,
				created_at, updated_at, last_seen_at, xui_config_json, renewal_config_json, entry_config_json
			) VALUES (?, ?, ?, '[]', ?, '', '', '', ?, ?, '', ?, ?, ?)
			ON CONFLICT(agent_id) DO UPDATE SET
				agent_name = CASE WHEN excluded.agent_name <> '' THEN excluded.agent_name ELSE agents.agent_name END,
				agent_token = CASE WHEN excluded.agent_token <> '' THEN excluded.agent_token ELSE agents.agent_token END,
				updated_at = excluded.updated_at
		`,
			agent.ID,
			agent.Name,
			sortOrder,
			agent.Token,
			now,
			now,
			xuiJSON,
			mustJSON(model.VPSRenewalConfig{}),
			mustJSON(model.AgentEntryConfig{}),
		)
		if err != nil {
			return fmt.Errorf("seed agent %s: %w", agent.ID, err)
		}
	}
	return nil
}

// RegisterAgentWithTokenOrLegacyBootstrap registers a new agent without a
// per-agent token, or refreshes an existing legacy agent when explicitly
// allowed by the caller. Existing agents otherwise require their token.
func (s *SQLiteStore) RegisterAgentWithTokenOrLegacyBootstrap(req model.AgentRegisterRequest, presentedAgentToken string, allowLegacyBootstrap bool) (model.AgentRegisterResponse, error) {
	if req.AgentID == "" {
		return model.AgentRegisterResponse{}, fmt.Errorf("agent_id is required")
	}
	// Customer-facing classification belongs to the Server's asset settings.
	req.SeedConfig.Entry.Classification = nil
	req.SeedConfig.Tags = model.WithoutLegacyAgentRoleTags(req.SeedConfig.Tags)

	now := time.Now().UTC()
	nowText := now.Format(time.RFC3339Nano)

	tx, err := s.db.Begin()
	if err != nil {
		return model.AgentRegisterResponse{}, fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback()

	record, found, err := s.loadAgentTx(tx, req.AgentID)
	if err != nil {
		return model.AgentRegisterResponse{}, err
	}
	if found && !allowLegacyBootstrap && record.AgentToken != "" && subtle.ConstantTimeCompare([]byte(record.AgentToken), []byte(presentedAgentToken)) != 1 {
		return model.AgentRegisterResponse{}, ErrAgentRegistrationUnauthorized
	}
	if len(req.SeedConfig.Tags) > 0 {
		settings, _, err := getAgentTagSettings(tx)
		if err != nil {
			return model.AgentRegisterResponse{}, err
		}
		req.SeedConfig.Tags = settings.active(normalizeTags(req.SeedConfig.Tags))
	}

	if !found {
		token, tokenErr := randomToken()
		if tokenErr != nil {
			return model.AgentRegisterResponse{}, tokenErr
		}
		sortOrder, sortErr := s.nextAgentSortOrderTx(tx)
		if sortErr != nil {
			return model.AgentRegisterResponse{}, sortErr
		}
		features := req.SeedConfig.Features
		features.RealmExplicitlyConfigured = false
		features.HAProxyExplicitlyConfigured = false
		features = applyAgentCapabilities(features, req.Capabilities)
		record = model.AgentRecord{
			AgentID:      req.AgentID,
			AgentName:    firstNonEmpty(req.AgentName, req.SeedConfig.AgentName, req.AgentID),
			SortOrder:    sortOrder,
			Tags:         normalizeTags(req.SeedConfig.Tags),
			AgentToken:   token,
			Hostname:     req.Hostname,
			PublicIPv4:   req.PublicIPv4,
			PublicIPv6:   req.PublicIPv6,
			RegisteredAt: now,
			UpdatedAt:    now,
			Config: model.ManagedAgentConfig{
				AgentID:             req.AgentID,
				AgentName:           firstNonEmpty(req.AgentName, req.SeedConfig.AgentName, req.AgentID),
				CustomerDisplayName: strings.TrimSpace(req.SeedConfig.CustomerDisplayName),
				SortOrder:           sortOrder,
				Tags:                normalizeTags(req.SeedConfig.Tags),
				Features:            features,
				Renewal:             normalizeRenewalConfig(req.SeedConfig.Renewal),
				Entry:               normalizeEntryConfig(req.SeedConfig.Entry),
				XUI:                 req.SeedConfig.XUI,
			},
			HasConfig: hasManagedConfig(req.SeedConfig),
		}
		record.CustomerDisplayName = record.Config.CustomerDisplayName
		record.Config.XUI = normalizeRegisteredXUIConfigForOS(record.Config.XUI, req.OS)
		xuiJSON, xuiErr := s.storedXUIConfigJSON(record.Config.XUI)
		if xuiErr != nil {
			return model.AgentRegisterResponse{}, xuiErr
		}
		_, err = tx.Exec(`
			INSERT INTO agents (
				agent_id, agent_name, customer_display_name, sort_order, agent_tags_json, agent_token, hostname, public_ipv4, public_ipv6,
				created_at, updated_at, last_seen_at, xui_config_json, renewal_config_json, entry_config_json
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', ?, ?, ?)
		`,
			record.AgentID,
			record.AgentName,
			record.CustomerDisplayName,
			record.SortOrder,
			managedTagsJSON(record.Config),
			record.AgentToken,
			record.Hostname,
			record.PublicIPv4,
			record.PublicIPv6,
			nowText,
			nowText,
			xuiJSON,
			mustJSON(record.Config.Renewal),
			mustJSON(record.Config.Entry),
		)
		if err != nil {
			return model.AgentRegisterResponse{}, fmt.Errorf("insert registered agent: %w", err)
		}
	} else {
		if record.AgentToken == "" {
			record.AgentToken, err = randomToken()
			if err != nil {
				return model.AgentRegisterResponse{}, err
			}
		}
		if record.AgentName == "" {
			record.AgentName = firstNonEmpty(req.AgentName, req.SeedConfig.AgentName, req.AgentID)
		}
		if record.Hostname == "" {
			record.Hostname = req.Hostname
		}
		if record.PublicIPv4 == "" {
			record.PublicIPv4 = req.PublicIPv4
		}
		if record.PublicIPv6 == "" {
			record.PublicIPv6 = req.PublicIPv6
		}
		if !hasXUIConfig(record.Config.XUI) && hasXUIConfig(req.SeedConfig.XUI) {
			record.Config.XUI = req.SeedConfig.XUI
		}
		record.Config.XUI = normalizeRegisteredXUIConfigForOS(record.Config.XUI, req.OS)
		if len(record.Config.Tags) == 0 && len(req.SeedConfig.Tags) > 0 {
			record.Config.Tags = normalizeTags(req.SeedConfig.Tags)
		}
		record.Config.Features = mergeAgentFeatures(record.Config.Features, req.SeedConfig.Features)
		record.Config.Features = applyAgentCapabilities(record.Config.Features, req.Capabilities)
		if record.CustomerDisplayName == "" && req.SeedConfig.CustomerDisplayName != "" {
			record.CustomerDisplayName = strings.TrimSpace(req.SeedConfig.CustomerDisplayName)
		}
		if !hasRenewalConfig(record.Config.Renewal) && hasRenewalConfig(req.SeedConfig.Renewal) {
			record.Config.Renewal = normalizeRenewalConfig(req.SeedConfig.Renewal)
		}
		if !hasEntryConfig(record.Config.Entry) && hasEntryConfig(req.SeedConfig.Entry) {
			classification := record.Config.Entry.Classification
			record.Config.Entry = normalizeEntryConfig(req.SeedConfig.Entry)
			record.Config.Entry.Classification = classification
		}
		record.Config.AgentID = req.AgentID
		record.Config.AgentName = record.AgentName
		record.Config.CustomerDisplayName = record.CustomerDisplayName
		record.Tags = cloneStrings(record.Config.Tags)
		record.UpdatedAt = now
		record.HasConfig = hasManagedConfig(record.Config)

		xuiJSON, xuiErr := s.storedXUIConfigJSON(record.Config.XUI)
		if xuiErr != nil {
			return model.AgentRegisterResponse{}, xuiErr
		}
		_, err = tx.Exec(`
			UPDATE agents
			SET
				agent_name = ?,
				customer_display_name = ?,
				agent_tags_json = ?,
				agent_token = ?,
				hostname = CASE WHEN ? <> '' THEN ? ELSE hostname END,
				public_ipv4 = CASE WHEN ? <> '' THEN ? ELSE public_ipv4 END,
				public_ipv6 = CASE WHEN ? <> '' THEN ? ELSE public_ipv6 END,
				updated_at = ?,
				xui_config_json = ?,
				renewal_config_json = ?,
				entry_config_json = ?
			WHERE agent_id = ?
			`,
			record.AgentName,
			record.CustomerDisplayName,
			managedTagsJSON(record.Config),
			record.AgentToken,
			req.Hostname,
			req.Hostname,
			req.PublicIPv4,
			req.PublicIPv4,
			req.PublicIPv6,
			req.PublicIPv6,
			nowText,
			xuiJSON,
			mustJSON(record.Config.Renewal),
			mustJSON(record.Config.Entry),
			req.AgentID,
		)
		if err != nil {
			return model.AgentRegisterResponse{}, fmt.Errorf("update registered agent: %w", err)
		}
	}

	for _, billing := range record.Config.Renewal.ClientBillings {
		if err := writeServicePeriod(tx, record.AgentID, billing, true); err != nil {
			return model.AgentRegisterResponse{}, err
		}
	}
	if err = tx.Commit(); err != nil {
		return model.AgentRegisterResponse{}, fmt.Errorf("commit transaction: %w", err)
	}

	return model.AgentRegisterResponse{
		AgentID:      record.AgentID,
		AgentName:    record.AgentName,
		AgentToken:   record.AgentToken,
		RegisteredAt: record.RegisteredAt,
		Config: model.ManagedAgentConfig{
			AgentID:             record.AgentID,
			AgentName:           record.AgentName,
			CustomerDisplayName: record.CustomerDisplayName,
			SortOrder:           record.SortOrder,
			Tags:                cloneStrings(record.Config.Tags),
			Features:            record.Config.Features,
			Renewal:             record.Config.Renewal,
			Entry:               record.Config.Entry,
			XUI:                 record.Config.XUI,
		},
	}, nil
}

func normalizeRegisteredXUIConfigForOS(cfg config.XUIConfig, osName string) config.XUIConfig {
	if !cfg.AutoInstall {
		return cfg
	}
	defaultDBPath := config.DefaultXUIDBPathForOS(osName)
	if strings.TrimSpace(cfg.DBPath) == "" {
		cfg.DBPath = defaultDBPath
		return cfg
	}
	if defaultDBPath == "" && cfg.DBPath == config.DefaultXUIDBPath {
		cfg.DBPath = ""
	}
	return cfg
}

func (s *SQLiteStore) GetAgent(agentID string) (model.AgentRecord, bool, error) {
	return s.loadAgent(agentID)
}

func (s *SQLiteStore) GetAgentConfig(agentID string) (model.ManagedAgentConfig, bool, error) {
	record, found, err := s.GetAgent(agentID)
	if err != nil || !found {
		return model.ManagedAgentConfig{}, found, err
	}
	cfg := record.Config
	cfg.AgentID = record.AgentID
	cfg.AgentName = record.AgentName
	cfg.CustomerDisplayName = record.CustomerDisplayName
	return cfg, true, nil
}

func (s *SQLiteStore) updateAgentConfig(agentID string, cfg model.ManagedAgentConfig, normalizeSortOrder bool) (model.AgentRecord, error) {
	if err := model.ValidateEntryConnection(cfg.Entry); err != nil {
		return model.AgentRecord{}, err
	}
	record, found, err := s.GetAgent(agentID)
	if err != nil {
		return model.AgentRecord{}, err
	}
	if !found {
		return model.AgentRecord{}, fmt.Errorf("agent not found")
	}

	record.AgentName = firstNonEmpty(cfg.AgentName, record.AgentName, agentID)
	record.CustomerDisplayName = strings.TrimSpace(cfg.CustomerDisplayName)
	cfg.Entry.Classification = record.Config.Entry.Classification
	tags := normalizeTags(cfg.Tags)
	for _, tag := range record.Tags {
		if model.IsLegacyAgentRoleTag(tag) {
			tags = append(tags, tag)
		}
	}
	record.Config = model.ManagedAgentConfig{
		AgentID:             agentID,
		AgentName:           record.AgentName,
		CustomerDisplayName: record.CustomerDisplayName,
		Tags:                normalizeTags(tags),
		Features:            cfg.Features,
		Renewal:             normalizeRenewalConfig(cfg.Renewal),
		Entry:               normalizeEntryConfig(cfg.Entry),
		XUI:                 cfg.XUI,
	}
	record.Tags = cloneStrings(record.Config.Tags)
	record.UpdatedAt = time.Now().UTC()
	if snapshot, ok := s.GetLatest(agentID); ok {
		summary := snapshot.Summary
		applyRenewalTrafficBaseline(&record.Config.Renewal, summary.NetTrafficSent, summary.NetTrafficRecv, summary.NetTrafficTotal, snapshot.ReportedAt)
	}
	record.HasConfig = hasManagedConfig(record.Config)

	xuiJSON, err := s.storedXUIConfigJSON(record.Config.XUI)
	if err != nil {
		return model.AgentRecord{}, err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return model.AgentRecord{}, err
	}
	defer tx.Rollback()
	stored, found, err := s.loadAgentTx(tx, agentID)
	if err != nil {
		return model.AgentRecord{}, err
	}
	if !found {
		return model.AgentRecord{}, fmt.Errorf("agent not found")
	}
	if len(record.Tags) > 0 {
		settings, _, err := getAgentTagSettings(tx)
		if err != nil {
			return model.AgentRecord{}, err
		}
		record.Config.Tags = settings.active(record.Config.Tags)
		record.Tags = cloneStrings(record.Config.Tags)
	}
	err = tx.QueryRow(`
		UPDATE agents
		SET agent_name = ?, customer_display_name = ?, agent_tags_json = ?, updated_at = ?, xui_config_json = ?, renewal_config_json = ?,
			entry_config_json = json_patch(?, json_object('classification', json_extract(entry_config_json, '$.classification')))
		WHERE agent_id = ?
		RETURNING sort_order
	`,
		record.AgentName,
		record.CustomerDisplayName,
		managedTagsJSON(record.Config),
		record.UpdatedAt.Format(time.RFC3339Nano),
		xuiJSON,
		mustJSON(record.Config.Renewal),
		mustJSON(record.Config.Entry),
		agentID,
	).Scan(&record.SortOrder)
	if err == sql.ErrNoRows {
		return model.AgentRecord{}, fmt.Errorf("agent not found")
	}
	if err != nil {
		return model.AgentRecord{}, fmt.Errorf("update agent config: %w", err)
	}
	if normalizeSortOrder {
		position := cfg.SortOrder
		if position == record.SortOrder {
			position = 0
		}
		if err := normalizeAgentSortOrders(tx, agentID, position); err != nil {
			return model.AgentRecord{}, err
		}
		if err := tx.QueryRow(`SELECT sort_order FROM agents WHERE agent_id = ?`, agentID).Scan(&record.SortOrder); err != nil {
			return model.AgentRecord{}, fmt.Errorf("load normalized agent sort order: %w", err)
		}
	}
	record.Config.SortOrder = record.SortOrder
	if err := recordServicePeriods(tx, agentID, stored.Config.Renewal.ClientBillings, record.Config.Renewal.ClientBillings); err != nil {
		return model.AgentRecord{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.AgentRecord{}, err
	}

	return record, nil
}

func (s *SQLiteStore) ValidateAgentToken(agentID, token string) bool {
	if agentID == "" || token == "" {
		return false
	}

	var storedToken string
	err := s.db.QueryRow(`SELECT agent_token FROM agents WHERE agent_id = ?`, agentID).Scan(&storedToken)
	if err != nil {
		return false
	}
	return storedToken != "" && subtle.ConstantTimeCompare([]byte(storedToken), []byte(token)) == 1
}

func (s *SQLiteStore) DeleteAgent(agentID string) error {
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return fmt.Errorf("agent_id is required")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin delete agent: %w", err)
	}
	defer tx.Rollback()

	tables := []string{
		"agent_network_tests",
		"agent_ping_samples",
		"network_interface_daily",
		"network_interface_counters",
		"network_interface_observations",
		"realm_traffic_daily",
		"realm_traffic_counters",
		"xui_actions",
		"config_audit_logs",
		"snapshot_component_events",
		"snapshots",
		"latest_snapshots",
		"customer_assignments",
		"area_manager_assignments",
		"area_manager_outbound_grants",
		"area_manager_agent_tags",
		"area_manager_agents",
	}
	for _, table := range tables {
		if _, err = tx.Exec(`DELETE FROM `+table+` WHERE agent_id = ?`, agentID); err != nil {
			return fmt.Errorf("delete %s for agent %s: %w", table, agentID, err)
		}
	}
	result, err := tx.Exec(`DELETE FROM agents WHERE agent_id = ?`, agentID)
	if err != nil {
		return fmt.Errorf("delete agent %s: %w", agentID, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read delete agent count: %w", err)
	}
	if affected == 0 {
		return fmt.Errorf("agent not found")
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("commit delete agent: %w", err)
	}
	return nil
}

func (s *SQLiteStore) nextAgentSortOrder() (int, error) {
	return nextAgentSortOrderQuery(s.db)
}

func (s *SQLiteStore) nextAgentSortOrderTx(tx *sql.Tx) (int, error) {
	return nextAgentSortOrderQuery(tx)
}

func nextAgentSortOrderQuery(db queryer) (int, error) {
	var maxOrder int
	if err := db.QueryRow(`SELECT COALESCE(MAX(sort_order), 0) FROM agents`).Scan(&maxOrder); err != nil {
		return 0, fmt.Errorf("load next agent sort order: %w", err)
	}
	return maxOrder + 1, nil
}

const agentSortOrderSQL = `a.sort_order <= 0, CASE WHEN a.sort_order > 0 THEN a.sort_order END, a.created_at, a.agent_id`

func normalizeAgentSortOrders(tx *sql.Tx, agentID string, position int) error {
	// A positive position inserts the moved Client before the current occupant.
	_, err := tx.Exec(`
		WITH positions AS (
			SELECT a.agent_id, ROW_NUMBER() OVER (ORDER BY `+agentSortOrderSQL+`) AS position
			FROM agents a
			WHERE :position <= 0 OR a.agent_id <> :agent_id
			UNION ALL
			SELECT :agent_id, :position WHERE :position > 0
		), ranked AS MATERIALIZED (
			SELECT agent_id, ROW_NUMBER() OVER (ORDER BY position, agent_id <> :agent_id) AS position
			FROM positions
		)
		UPDATE agents
		SET sort_order = ranked.position
		FROM ranked
		WHERE agents.agent_id = ranked.agent_id AND agents.sort_order <> ranked.position
	`, sql.Named("position", position), sql.Named("agent_id", agentID))
	if err != nil {
		return fmt.Errorf("normalize agent sort orders: %w", err)
	}
	return nil
}

func (s *SQLiteStore) ListAgents() ([]model.AgentRecord, error) {
	agents, _, err := s.ListAgentsWithLatestSnapshots()
	return agents, err
}

func (s *SQLiteStore) ListAgentsWithLatestSnapshots() ([]model.AgentRecord, []model.AgentSnapshot, error) {
	rows, err := s.db.Query(`
		SELECT
			a.agent_id,
			a.agent_name,
			a.customer_display_name,
			a.sort_order,
			a.agent_tags_json,
			a.agent_token,
			a.hostname,
			a.public_ipv4,
			a.public_ipv6,
			a.created_at,
			a.updated_at,
			a.last_seen_at,
			a.xui_config_json,
			a.renewal_config_json,
			a.entry_config_json,
			ls.reported_at,
			ls.snapshot_json
		FROM agents a
		LEFT JOIN latest_snapshots ls ON ls.agent_id = a.agent_id
		ORDER BY ` + agentSortOrderSQL + `
	`)
	if err != nil {
		return nil, nil, fmt.Errorf("list agents: %w", err)
	}
	defer rows.Close()

	agents := make([]model.AgentRecord, 0)
	snapshots := make([]model.AgentSnapshot, 0)
	for rows.Next() {
		var (
			record         model.AgentRecord
			createdAtText  string
			updatedAtText  string
			lastSeenText   string
			tagsJSON       string
			xuiJSON        string
			renewalJSON    string
			entryJSON      string
			reportedAtText sql.NullString
			snapshotJSON   sql.NullString
		)
		if err := rows.Scan(
			&record.AgentID,
			&record.AgentName,
			&record.CustomerDisplayName,
			&record.SortOrder,
			&tagsJSON,
			&record.AgentToken,
			&record.Hostname,
			&record.PublicIPv4,
			&record.PublicIPv6,
			&createdAtText,
			&updatedAtText,
			&lastSeenText,
			&xuiJSON,
			&renewalJSON,
			&entryJSON,
			&reportedAtText,
			&snapshotJSON,
		); err != nil {
			return nil, nil, fmt.Errorf("scan agent row: %w", err)
		}

		record.RegisteredAt = parseTime(createdAtText)
		record.UpdatedAt = parseTime(updatedAtText)
		if lastSeenText != "" {
			lastSeen := parseTime(lastSeenText)
			record.LastSeenAt = &lastSeen
		}
		record.Config, err = s.parseManagedConfig(record.AgentID, record.AgentName, record.CustomerDisplayName, record.SortOrder, tagsJSON, xuiJSON, renewalJSON, entryJSON)
		if err != nil {
			return nil, nil, err
		}
		record.Tags = cloneStrings(record.Config.Tags)
		record.HasConfig = hasManagedConfig(record.Config)

		if reportedAtText.Valid && reportedAtText.String != "" {
			reportedAt := parseTime(reportedAtText.String)
			record.ReportedAt = &reportedAt
		}
		if snapshotJSON.Valid && snapshotJSON.String != "" {
			var snapshot model.AgentSnapshot
			if err := json.Unmarshal([]byte(snapshotJSON.String), &snapshot); err == nil {
				record.Version = snapshot.Version
				record.OS = snapshot.OS
				record.Arch = snapshot.Arch
				record.SystemVersion = snapshot.SystemVersion
				record.Summary = snapshot.Summary
				snapshots = append(snapshots, snapshot)
				if record.Hostname == "" {
					record.Hostname = snapshot.Summary.Hostname
				}
				if record.PublicIPv4 == "" {
					record.PublicIPv4 = snapshot.Summary.PublicIPv4
				}
				if record.PublicIPv6 == "" {
					record.PublicIPv6 = snapshot.Summary.PublicIPv6
				}
			}
		}

		agents = append(agents, record)
	}
	sort.Slice(snapshots, func(i, j int) bool {
		return snapshots[i].ReportedAt.After(snapshots[j].ReportedAt)
	})
	return agents, snapshots, nil
}

func (s *SQLiteStore) loadAgent(agentID string) (model.AgentRecord, bool, error) {
	return s.loadAgentQuery(s.db, agentID)
}

func (s *SQLiteStore) loadAgentTx(tx *sql.Tx, agentID string) (model.AgentRecord, bool, error) {
	return s.loadAgentQuery(tx, agentID)
}

func (s *SQLiteStore) loadAgentQuery(db queryer, agentID string) (model.AgentRecord, bool, error) {
	var (
		record        model.AgentRecord
		createdAtText string
		updatedAtText string
		lastSeenText  string
		tagsJSON      string
		xuiJSON       string
		renewalJSON   string
		entryJSON     string
	)
	err := db.QueryRow(`
		SELECT agent_id, agent_name, customer_display_name, sort_order, agent_tags_json, agent_token, hostname, public_ipv4, public_ipv6,
		       created_at, updated_at, last_seen_at, xui_config_json, renewal_config_json, entry_config_json
		FROM agents
		WHERE agent_id = ?
	`, agentID).Scan(
		&record.AgentID,
		&record.AgentName,
		&record.CustomerDisplayName,
		&record.SortOrder,
		&tagsJSON,
		&record.AgentToken,
		&record.Hostname,
		&record.PublicIPv4,
		&record.PublicIPv6,
		&createdAtText,
		&updatedAtText,
		&lastSeenText,
		&xuiJSON,
		&renewalJSON,
		&entryJSON,
	)
	if err == sql.ErrNoRows {
		return model.AgentRecord{}, false, nil
	}
	if err != nil {
		return model.AgentRecord{}, false, fmt.Errorf("load agent %s: %w", agentID, err)
	}

	record.RegisteredAt = parseTime(createdAtText)
	record.UpdatedAt = parseTime(updatedAtText)
	if lastSeenText != "" {
		lastSeen := parseTime(lastSeenText)
		record.LastSeenAt = &lastSeen
	}
	record.Config, err = s.parseManagedConfig(record.AgentID, record.AgentName, record.CustomerDisplayName, record.SortOrder, tagsJSON, xuiJSON, renewalJSON, entryJSON)
	if err != nil {
		return model.AgentRecord{}, false, err
	}
	record.Tags = cloneStrings(record.Config.Tags)
	record.HasConfig = hasManagedConfig(record.Config)
	return record, true, nil
}
