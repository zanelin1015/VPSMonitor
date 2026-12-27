package server

import (
	"fmt"
	"strings"

	"bridge-core/internal/model"
)

type authorizationEntry struct {
	AgentID   string
	InboundID int
}

type authorizationMatch struct {
	Name       string `json:"name"`
	InboundTag string `json:"inbound_tag,omitempty"`
	InboundID  int    `json:"inbound_id"`
	Enabled    bool   `json:"enabled"`
}

type authorizationState struct {
	Status  string               `json:"status"`
	Entries []authorizationMatch `json:"entries,omitempty"`
}

// Both authorization dialogs must resolve a single client in the final inbound.
// Only legacy selections without an ID can match by email.
func uniqueXrayClient(overview *model.XUIOverview, inboundID int, clientID, email string) (*model.XUIClientView, error) {
	if overview == nil || inboundID <= 0 || (clientID == "" && email == "") {
		return nil, fmt.Errorf("请选择已上报的 Xray 入站和客户端")
	}
	var selected *model.XUIClientView
	for i := range overview.Clients {
		client := &overview.Clients[i]
		if client.InboundID != inboundID {
			continue
		}
		if clientID != "" {
			if client.ClientID != clientID {
				continue
			}
		} else if !strings.EqualFold(strings.TrimSpace(client.Email), email) {
			continue
		}
		if selected != nil {
			return nil, fmt.Errorf("Xray 客户端无法唯一识别")
		}
		selected = client
	}
	if selected == nil {
		return nil, fmt.Errorf("所选 Xray 客户端不存在")
	}
	return selected, nil
}

// A listener is the unit of an explicit grant. Its final Xray inbound and
// client identify the shared account across direct, Realm and HAProxy paths.
type customerAuthorizationMatcher struct {
	context        forwardedOverviewContext
	sources        map[authorizationEntry]authorizationEntry
	entry          authorizationEntry
	source         authorizationEntry
	clientID       string
	email          string
	uniqueEmail    bool
	wholeNode      bool
	showAgentNames bool
}

func newCustomerAuthorizationMatcher(target model.CustomerAssignmentRequest, context forwardedOverviewContext) *customerAuthorizationMatcher {
	m := &customerAuthorizationMatcher{
		context: context, sources: make(map[authorizationEntry]authorizationEntry),
		entry:     authorizationEntry{target.AgentID, target.InboundID},
		wholeNode: target.ClientID == "" && target.ClientEmail == "",
	}
	if m.wholeNode {
		return m
	}
	source := m.resolve(m.entry)
	overview := context.targetOverviewByAgent[source.AgentID]
	selected, err := uniqueXrayClient(overview, source.InboundID, target.ClientID, target.ClientEmail)
	if err != nil {
		return m
	}
	m.source, m.clientID, m.email = source, selected.ClientID, strings.TrimSpace(selected.Email)
	m.uniqueEmail = target.ClientID == ""
	if target.ClientID != "" && m.email != "" {
		_, err := uniqueXrayClient(overview, source.InboundID, "", m.email)
		m.uniqueEmail = err == nil
	}
	return m
}

func (m *customerAuthorizationMatcher) resolve(entry authorizationEntry) authorizationEntry {
	if source, ok := m.sources[entry]; ok {
		return source
	}
	var source authorizationEntry
	agent := m.context.agentMap[entry.AgentID]
	rule := findCustomerEntranceRule(agent.Entry, entry.InboundID)
	switch {
	case rule.enabled:
		if resolution := rule.resolve(agent, m.context); resolution.Resolved {
			source = authorizationEntry{resolution.FinalAgentID, resolution.FinalNode.ID}
		}
	case rule.kind == "" && m.context.targetOverviewByAgent[entry.AgentID] != nil:
		for _, node := range m.context.targetOverviewByAgent[entry.AgentID].Nodes {
			if node.ID == entry.InboundID {
				source = entry
				break
			}
		}
	}
	m.sources[entry] = source
	return source
}

func (m *customerAuthorizationMatcher) describe(entry authorizationEntry, name, tag string, enabled bool) authorizationMatch {
	if m.showAgentNames {
		name = firstNonEmptyString(m.context.agentMap[entry.AgentID].AgentName, name)
	}
	return authorizationMatch{
		Name: firstNonEmptyString(name, tag, "入口"), InboundTag: tag, InboundID: entry.InboundID, Enabled: enabled,
	}
}

func (m *customerAuthorizationMatcher) check(assignments []model.CustomerAssignment) authorizationState {
	if !m.wholeNode && m.source.AgentID == "" {
		return authorizationState{Status: "unresolved"}
	}
	state := authorizationState{Status: "available"}
	seen := make(map[authorizationEntry]int)
	var active, unresolved bool
	for _, grant := range assignments {
		entry := authorizationEntry{grant.AgentID, grant.InboundID}
		if m.wholeNode {
			if entry != m.entry || grant.ClientID != "" || grant.ClientEmail != "" {
				continue
			}
		} else {
			// Only a legacy grant without a stable ID may fall back to email.
			sameEmail := m.email != "" && strings.EqualFold(strings.TrimSpace(grant.ClientEmail), m.email)
			if grant.ClientID != "" && grant.ClientID != m.clientID {
				if entry == m.entry && sameEmail {
					unresolved = true // Stale binding at this listener; do not overwrite it.
				}
				continue
			}
			if grant.ClientID == "" && !sameEmail {
				continue
			}
			source := m.resolve(entry)
			if source.AgentID == "" || (source == m.source && grant.ClientID == "" && !m.uniqueEmail) {
				unresolved = true
				continue
			}
			if source != m.source {
				continue
			}
		}

		active = active || grant.Enabled
		if index, ok := seen[entry]; ok {
			state.Entries[index].Enabled = state.Entries[index].Enabled || grant.Enabled
			continue
		}
		seen[entry] = len(state.Entries)
		state.Entries = append(state.Entries, m.describe(entry, grant.PublicClientName, grant.InboundTag, grant.Enabled))
	}
	currentIndex, current := seen[m.entry]
	switch {
	case current && state.Entries[currentIndex].Enabled:
		state.Status = "current"
	case current:
		state.Status = "disabled"
	case unresolved:
		state.Status = "unresolved"
	case active:
		state.Status = "other"
	case len(state.Entries) != 0:
		state.Status = "disabled"
	}
	return state
}
