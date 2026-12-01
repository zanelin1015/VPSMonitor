package store

import (
	"database/sql"
	"fmt"
)

func (s *SQLiteStore) migrateLegacySchema() error {
	if err := s.ensureColumn("area_manager_assignments", "node_only", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if err := s.ensureColumn("agents", "agent_tags_json", "TEXT NOT NULL DEFAULT '[]'"); err != nil {
		return err
	}
	if err := s.ensureColumn("agents", "customer_display_name", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := s.ensureColumn("agents", "sort_order", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if err := s.ensureAgentSortOrders(); err != nil {
		return err
	}
	if err := s.ensureColumn("agents", "renewal_config_json", "TEXT NOT NULL DEFAULT '{}'"); err != nil {
		return err
	}
	if err := s.ensureColumn("agents", "entry_config_json", "TEXT NOT NULL DEFAULT '{}'"); err != nil {
		return err
	}
	if err := s.ensureColumn("admin_accounts", "avatar_url", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := s.ensureColumn("admin_sessions", "role", "TEXT NOT NULL DEFAULT 'admin'"); err != nil {
		return err
	}
	if err := s.ensureColumn("admin_sessions", "account_id", "INTEGER NOT NULL DEFAULT 1"); err != nil {
		return err
	}
	if err := s.ensureColumn("customer_accounts", "subscription_token", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := s.ensureColumn("customer_accounts", "owner_type", "TEXT NOT NULL DEFAULT 'admin'"); err != nil {
		return err
	}
	if err := s.ensureColumn("customer_accounts", "owner_id", "INTEGER NOT NULL DEFAULT 1"); err != nil {
		return err
	}
	if err := s.ensureColumn("customer_accounts", "guest_ip", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := s.ensureColumn("customer_accounts", "guest_expires_at", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := s.ensureColumn("customer_sessions", "refresh_token_hash", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := s.ensureColumn("area_manager_accounts", "billing_enabled", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if err := s.ensureColumn("area_manager_accounts", "revenue_amount", "REAL NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if err := s.ensureColumn("area_manager_accounts", "revenue_currency", "TEXT NOT NULL DEFAULT 'CNY'"); err != nil {
		return err
	}
	if err := s.ensureColumn("area_manager_accounts", "revenue_cycle", "TEXT NOT NULL DEFAULT 'month'"); err != nil {
		return err
	}
	if err := s.ensureColumn("area_manager_accounts", "outbound_create_enabled", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if err := s.ensureColumn("area_manager_accounts", "recommendation_token", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if _, err := s.db.Exec(`DROP INDEX IF EXISTS idx_customer_accounts_guest_ip`); err != nil {
		return fmt.Errorf("drop legacy guest customer index: %w", err)
	}
	if _, err := s.db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_customer_accounts_guest_scope ON customer_accounts(guest_ip, owner_type, owner_id) WHERE guest_ip <> ''`); err != nil {
		return fmt.Errorf("init guest customer index: %w", err)
	}
	if _, err := s.db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_area_manager_recommendation_token ON area_manager_accounts(recommendation_token) WHERE recommendation_token <> ''`); err != nil {
		return fmt.Errorf("init area manager recommendation index: %w", err)
	}
	for _, column := range []struct {
		name       string
		definition string
	}{
		{name: "client_id", definition: "TEXT NOT NULL DEFAULT ''"},
		{name: "price_mode", definition: "TEXT NOT NULL DEFAULT 'inherit'"},
		{name: "revenue_amount", definition: "REAL"},
		{name: "revenue_currency", definition: "TEXT NOT NULL DEFAULT 'CNY'"},
		{name: "revenue_cycle", definition: "TEXT NOT NULL DEFAULT 'month'"},
	} {
		if err := s.ensureColumn("customer_assignments", column.name, column.definition); err != nil {
			return err
		}
	}
	if err := s.ensureColumn("xui_actions", "created_by_role", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := s.ensureColumn("xui_actions", "created_by_account_id", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if err := s.ensureColumn("xui_actions", "created_by_username", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	for _, column := range []struct {
		name       string
		definition string
	}{
		{name: "disk_used", definition: "INTEGER"},
		{name: "disk_total", definition: "INTEGER"},
		{name: "net_traffic_sent", definition: "INTEGER"},
		{name: "net_traffic_recv", definition: "INTEGER"},
		{name: "net_traffic_total", definition: "INTEGER"},
		{name: "net_io_up", definition: "INTEGER"},
		{name: "net_io_down", definition: "INTEGER"},
		{name: "history_version", definition: "INTEGER"},
	} {
		if err := s.ensureColumn("snapshots", column.name, column.definition); err != nil {
			return err
		}
	}
	for _, column := range []struct{ name, definition string }{
		{"area_manager_id", "INTEGER NOT NULL DEFAULT 0"},
		{"notify_expiry", "INTEGER NOT NULL DEFAULT 1"},
		{"notify_support", "INTEGER NOT NULL DEFAULT 1"},
	} {
		if err := s.ensureColumn("telegram_bots", column.name, column.definition); err != nil {
			return err
		}
	}
	if _, err := s.db.Exec(`CREATE TRIGGER IF NOT EXISTS delete_area_manager_telegram_bots
        AFTER DELETE ON area_manager_accounts BEGIN
            DELETE FROM telegram_bots WHERE area_manager_id = OLD.id;
        END`); err != nil {
		return fmt.Errorf("init area telegram cleanup trigger: %w", err)
	}
	return nil
}

func (s *SQLiteStore) retireLegacySettings() error {
	// Retired installer credentials must not survive as unused plaintext or
	// require decryption when opening a database created by an older version.
	if _, err := s.db.Exec(`
		UPDATE app_settings
		SET value_json = json_set(json_remove(value_json,
			'$.xui_username', '$.xui_password', '$.xui_panel_port',
			'$.xui_web_path', '$.xui_install_script_url'), '$.xui_auto_install', json('false'))
		WHERE key = 'client_install' AND json_valid(value_json)
	`); err != nil {
		return fmt.Errorf("retire x-ui installer settings: %w", err)
	}
	return s.retireLegacyTrafficResetActions()
}

func (s *SQLiteStore) ensureAgentSortOrders() error {
	rows, err := s.db.Query(`
		SELECT agent_id
		FROM agents
		WHERE sort_order <= 0
		ORDER BY created_at ASC, agent_id ASC
	`)
	if err != nil {
		return fmt.Errorf("query agents without sort order: %w", err)
	}
	defer rows.Close()

	agentIDs := make([]string, 0)
	for rows.Next() {
		var agentID string
		if err := rows.Scan(&agentID); err != nil {
			return fmt.Errorf("scan agent without sort order: %w", err)
		}
		agentIDs = append(agentIDs, agentID)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate agents without sort order: %w", err)
	}
	if len(agentIDs) == 0 {
		return nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin sort order backfill: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	sortOrder, err := s.nextAgentSortOrderTx(tx)
	if err != nil {
		return err
	}
	for _, agentID := range agentIDs {
		if _, err = tx.Exec(`UPDATE agents SET sort_order = ? WHERE agent_id = ?`, sortOrder, agentID); err != nil {
			return fmt.Errorf("backfill sort order for %s: %w", agentID, err)
		}
		sortOrder++
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("commit sort order backfill: %w", err)
	}
	return nil
}

func (s *SQLiteStore) ensureColumn(tableName, columnName, definition string) error {
	rows, err := s.db.Query(`PRAGMA table_info(` + tableName + `)`)
	if err != nil {
		return fmt.Errorf("query table info for %s: %w", tableName, err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			cid        int
			name       string
			columnType string
			notNull    int
			defaultVal sql.NullString
			pk         int
		)
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultVal, &pk); err != nil {
			return fmt.Errorf("scan table info for %s: %w", tableName, err)
		}
		if name == columnName {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate table info for %s: %w", tableName, err)
	}

	if _, err := s.db.Exec(`ALTER TABLE ` + tableName + ` ADD COLUMN ` + columnName + ` ` + definition); err != nil {
		return fmt.Errorf("add column %s.%s: %w", tableName, columnName, err)
	}
	return nil
}
