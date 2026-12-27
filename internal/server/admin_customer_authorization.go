package server

import (
	"encoding/json"
	"net/http"
	"strings"

	"bridge-core/internal/model"
)

type customerAuthorizationRequest struct {
	Target      model.CustomerAssignmentRequest `json:"target"`
	Preview     bool                            `json:"preview"`
	CustomerIDs []int64                         `json:"customer_ids"`
	AppendEntry bool                            `json:"append_entry"`
}

type customerAuthorizationRow struct {
	model.CustomerUser
	authorizationState
	Created bool   `json:"created,omitempty"`
	Error   string `json:"error,omitempty"`
}

func (a *App) handleCustomerBatchAuthorization(w http.ResponseWriter, r *http.Request, user model.AdminUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req customerAuthorizationRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil || (!req.Preview && len(req.CustomerIDs) == 0) ||
		(req.AppendEntry && (req.Preview || len(req.CustomerIDs) != 1)) {
		writeError(w, http.StatusBadRequest, "请选择要授权的用户，追加入口仅限单个用户")
		return
	}
	// Quick authorization always inherits pricing and never modifies existing grants.
	target := model.CustomerAssignmentRequest{
		AgentID: strings.TrimSpace(req.Target.AgentID), InboundID: req.Target.InboundID,
		InboundTag: strings.TrimSpace(req.Target.InboundTag), PublicClientName: req.Target.PublicClientName,
		ClientID: strings.TrimSpace(req.Target.ClientID), ClientEmail: strings.TrimSpace(req.Target.ClientEmail),
		PriceMode: "inherit",
	}
	if target.AgentID == "" || target.InboundID <= 0 {
		writeError(w, http.StatusBadRequest, "请选择要授权的入口")
		return
	}
	if !a.adminCanAccessAgent(user, target.AgentID) || (isAreaManager(user) && !a.areaManagerCustomerAssignmentAllowed(user, target)) {
		writeError(w, http.StatusForbidden, "节点或客户端不在当前账号的授权范围内")
		return
	}
	var context forwardedOverviewContext
	if target.ClientID != "" || target.ClientEmail != "" {
		agents, err := a.store.ListAgents()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		context = buildForwardedOverviewContext(agents, a.store.ListLatest())
	}
	matcher := newCustomerAuthorizationMatcher(target, context)
	matcher.showAgentNames = isRootAdmin(user) || isOperatorAdmin(user)
	if matcher.source.AgentID != "" {
		// Do not accept an allowed email paired with a different client's ID.
		target.ClientID, target.ClientEmail = matcher.clientID, matcher.email
		if isAreaManager(user) && target.ClientEmail != req.Target.ClientEmail && !a.areaManagerCustomerAssignmentAllowed(user, target) {
			writeError(w, http.StatusForbidden, "客户端不在当前账号的授权范围内")
			return
		}
	}

	w.Header().Set("Cache-Control", "no-store")
	if req.Preview {
		customers, err := a.customersForAdmin(user)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		result := make([]customerAuthorizationRow, 0, len(customers))
		for _, customer := range customers {
			result = append(result, customerAuthorizationRow{
				CustomerUser: customer.CustomerUser, authorizationState: matcher.check(customer.Assignments),
			})
		}
		writeJSON(w, http.StatusOK, result)
		return
	}

	var ownerID int64
	if !isRootAdmin(user) && !isOperatorAdmin(user) {
		ownerID = user.ID
	}
	result := make([]customerAuthorizationRow, 0, len(req.CustomerIDs))
	seen := make(map[int64]bool)
	for _, id := range req.CustomerIDs {
		if r.Context().Err() != nil {
			return
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		row := customerAuthorizationRow{CustomerUser: model.CustomerUser{ID: id}}
		created, err := a.store.CreateCustomerAuthorizationIf(r.Context(), id, ownerID, target, func(customer model.CustomerAdminView) bool {
			row.CustomerUser = customer.CustomerUser
			row.authorizationState = matcher.check(customer.Assignments)
			return (!req.AppendEntry && row.Status == "available") || (req.AppendEntry && row.Status == "other")
		})
		switch {
		case err != nil:
			row.Error = err.Error()
		case created:
			row.Created, row.Status = true, "current"
			row.Entries = append(row.Entries, matcher.describe(matcher.entry, target.PublicClientName, target.InboundTag, true))
		case row.Status == "unresolved":
			row.Error = "链路或客户端绑定待确认，请刷新后核对"
		case req.AppendEntry && row.Status != "current":
			row.Error = "已有授权发生变化，请核对后重试"
		}
		result = append(result, row)
	}
	writeJSON(w, http.StatusOK, result)
}
