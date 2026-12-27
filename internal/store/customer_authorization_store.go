package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"bridge-core/internal/model"
)

// CreateCustomerAuthorizationIf serializes the final check and insert, including
// competing grants on different listeners. allow must only use in-memory data.
func (s *SQLiteStore) CreateCustomerAuthorizationIf(ctx context.Context, customerID, areaOwnerID int64, req model.CustomerAssignmentRequest, allow func(model.CustomerAdminView) bool) (bool, error) {
	grant, err := s.normalizeCustomerAssignmentRequest(req, true)
	if err != nil {
		return false, err
	}
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return false, err
	}
	defer conn.Close()
	// Acquire the SQLite write lock before reading, even with several HTTP
	// workers or processes sharing the same database.
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return false, err
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
		}
	}()

	user, err := scanCustomerUser(conn.QueryRowContext(ctx, selectCustomerUsers+` WHERE id = ? AND guest_ip = ''
		  AND (? = 0 OR (owner_type = ? AND owner_id = ?))`,
		customerID, areaOwnerID, model.AdminRoleAreaManager, areaOwnerID))
	if err == sql.ErrNoRows {
		return false, fmt.Errorf("用户已删除或不再具有访问权限")
	}
	if err != nil {
		return false, err
	}
	assignments, err := readCustomerAssignments(conn.QueryContext(ctx,
		selectCustomerAssignments+" WHERE customer_id = ? ORDER BY created_at DESC, id DESC", customerID))
	if err != nil {
		return false, err
	}
	if !allow(model.CustomerAdminView{CustomerUser: user, Assignments: assignments}) {
		return false, nil
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = conn.ExecContext(ctx, `
		INSERT INTO customer_assignments (
			customer_id, agent_id, inbound_id, inbound_tag, client_id, client_email, public_client_name, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		customerID, grant.AgentID, grant.InboundID, grant.InboundTag, grant.ClientID, grant.ClientEmail, grant.PublicClientName, now, now)
	if err != nil {
		return false, err
	}
	_, err = conn.ExecContext(ctx, "COMMIT")
	committed = err == nil
	return committed, err
}
