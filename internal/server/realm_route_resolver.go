package server

import (
	"fmt"
	"strconv"
	"strings"

	"bridge-core/internal/model"
)

const maxRealmForwardDepth = 16

type realmForwardHop struct {
	SourceAgentID string
	Rule          model.RealmForwardRule
}

type realmForwardResolution struct {
	Resolved         bool
	LoopDetected     bool
	UnresolvedReason string
	FinalAgentID     string
	FinalPort        int
	FinalNode        model.XUINodeView
	Hops             []realmForwardHop
}

func resolveRealmForwardTarget(
	sourceAgentID string,
	rule model.RealmForwardRule,
	agentMap map[string]model.DashboardAgentView,
	overviewByAgent map[string]*model.XUIOverview,
) realmForwardResolution {
	resolution := realmForwardResolution{
		Hops: []realmForwardHop{{SourceAgentID: sourceAgentID, Rule: rule}},
	}
	visited := map[string]struct{}{
		realmForwardEndpointKey(sourceAgentID, rule.ListenPort): {},
	}
	currentRule := rule
	for depth := 0; depth < maxRealmForwardDepth; depth++ {
		targetAgentID := findRealmTargetAgentID(currentRule, agentMap)
		if targetAgentID == "" {
			resolution.UnresolvedReason = fmt.Sprintf("Realm target %s:%d does not match a registered Client", currentRule.TargetAddress, currentRule.TargetPort)
			return resolution
		}
		targetKey := realmForwardEndpointKey(targetAgentID, currentRule.TargetPort)
		if _, seen := visited[targetKey]; seen {
			resolution.LoopDetected = true
			resolution.UnresolvedReason = "detected a Realm forwarding loop"
			return resolution
		}
		visited[targetKey] = struct{}{}

		targetAgent := agentMap[targetAgentID]
		scope := realmDestinationScope(targetAgent.Entry, currentRule.TargetAddress)
		if targetOverview := overviewByAgent[targetAgentID]; targetOverview != nil {
			if node, ok := realmTargetNode(targetOverview.Nodes, currentRule.TargetPort, targetAgent.Entry, scope); ok {
				resolution.Resolved = true
				resolution.FinalAgentID = targetAgentID
				resolution.FinalPort = currentRule.TargetPort
				resolution.FinalNode = node
				return resolution
			}
		}

		if !realmForwardingActive(targetAgent.Entry.PortForwarding) {
			resolution.UnresolvedReason = fmt.Sprintf("%s has Realm forwarding disabled", firstNonEmptyString(targetAgent.AgentName, targetAgentID))
			return resolution
		}
		var nextRule model.RealmForwardRule
		var ok bool
		for _, candidate := range targetAgent.Entry.PortForwarding.Rules {
			target := model.EntryTarget{Type: "realm", ID: candidate.ID, Port: candidate.ListenPort, Transport: forwardEntryTransport(candidate.Network)}
			if candidate.Enabled && entryTargetMatchesPort(targetAgent.Entry, target, currentRule.TargetPort, scope) {
				nextRule, ok = candidate, true
				break
			}
		}
		if !ok {
			nextRule, ok = realmRuleListeningOnPort(targetAgent.Entry.PortForwarding.Rules, currentRule.TargetPort)
		}
		if !ok {
			resolution.UnresolvedReason = fmt.Sprintf("%s:%d is neither an x-ui inbound nor an enabled Realm listener", firstNonEmptyString(targetAgent.AgentName, targetAgentID), currentRule.TargetPort)
			return resolution
		}
		resolution.Hops = append(resolution.Hops, realmForwardHop{SourceAgentID: targetAgentID, Rule: nextRule})
		currentRule = nextRule
	}
	resolution.UnresolvedReason = fmt.Sprintf("Realm forwarding exceeded %d hops", maxRealmForwardDepth)
	return resolution
}

func realmForwardingActive(cfg model.RealmForwardConfig) bool {
	return cfg.Enabled && !strings.EqualFold(strings.TrimSpace(cfg.Backend), "none")
}

func realmForwardEndpointKey(agentID string, port int) string {
	return fmt.Sprintf("%s\x00%d", strings.TrimSpace(agentID), port)
}

func realmRuleListeningOnPort(rules []model.RealmForwardRule, port int) (model.RealmForwardRule, bool) {
	for _, rule := range rules {
		if rule.Enabled && rule.ListenPort == port && rule.TargetPort > 0 &&
			(strings.TrimSpace(rule.TargetAddress) != "" || strings.TrimSpace(rule.TargetAgentID) != "") {
			return rule, true
		}
	}
	return model.RealmForwardRule{}, false
}

func realmDestinationScope(entry model.AgentEntryConfig, host string) string {
	c := entry.Connection
	ixHost := normalizeCustomerShareHost(c.IXInternalAddress)
	if c.HasIX() && (c.PublicAccess == "none" || ixHost != "" && strings.EqualFold(normalizeCustomerShareHost(host), ixHost)) {
		return model.EntryScopeIX
	}
	return model.EntryScopePublic
}

func realmTargetNode(nodes []model.XUINodeView, port int, entry model.AgentEntryConfig, scope string) (model.XUINodeView, bool) {
	for _, node := range nodes {
		if entryTargetMatchesPort(entry, model.EntryTarget{Type: "xui", ID: strconv.Itoa(node.ID), Port: node.Port, Transport: model.XUIEntryTransport(node)}, port, scope) {
			return node, true
		}
	}
	for _, node := range nodes {
		endpoint := node.ExportEndpoint
		if scope == model.EntryScopeIX {
			endpoint = node.IXExportEndpoint
		}
		if endpoint != nil && endpoint.Error == "" && endpoint.Port == port {
			return node, true
		}
	}
	for _, node := range nodes {
		if node.Port == port {
			return node, true
		}
	}
	for _, node := range nodes {
		if node.Port == 0 && node.ID == port {
			return node, true
		}
	}
	return model.XUINodeView{}, false
}

func entryTargetMatchesPort(entry model.AgentEntryConfig, target model.EntryTarget, port int, scope string) bool {
	for _, mapping := range entry.Mappings {
		if !mapping.UseForExport || mapping.TargetType != target.Type || mapping.TargetID != target.ID {
			continue
		}
		if mapping.ExportScope() != scope {
			continue
		}
		endpoint := model.ResolveMappedEntryEndpoint(entry, mapping, target)
		if endpoint.Error == "" && endpoint.Port == port {
			return true
		}
	}
	var endpoint model.EntryEndpoint
	if scope == model.EntryScopeIX {
		endpoint = model.ResolveIXEntryEndpoint(entry, target)
	} else {
		endpoint = model.ResolveEntryEndpoint(entry, target, entry.ImportDomain)
	}
	return endpoint.Error == "" && endpoint.Mapped && endpoint.Port == port
}

func realmClientMatchesNode(client model.XUIClientView, node model.XUINodeView) bool {
	if node.ID > 0 && client.InboundID > 0 {
		return node.ID == client.InboundID
	}
	return node.Tag != "" && client.InboundTag == node.Tag
}

func realmForwardResolutionNote(host string, listenPort int, resolution realmForwardResolution, agentMap map[string]model.DashboardAgentView) string {
	parts := []string{fmt.Sprintf("%s:%d", host, listenPort)}
	for _, hop := range resolution.Hops[1:] {
		agent := agentMap[hop.SourceAgentID]
		parts = append(parts, fmt.Sprintf("%s:%d", firstNonEmptyString(agent.AgentName, hop.SourceAgentID), hop.Rule.ListenPort))
	}
	finalAgent := agentMap[resolution.FinalAgentID]
	parts = append(parts, fmt.Sprintf("%s:%d", firstNonEmptyString(finalAgent.AgentName, resolution.FinalAgentID), resolution.FinalPort))
	return "Realm 入口 " + strings.Join(parts, " -> ")
}

func haProxyForwardResolutionNote(host string, listenPort int, resolution realmForwardResolution, agentMap map[string]model.DashboardAgentView) string {
	parts := []string{fmt.Sprintf("%s:%d", host, listenPort)}
	for _, hop := range resolution.Hops {
		agent := agentMap[hop.SourceAgentID]
		parts = append(parts, fmt.Sprintf("%s:%d", firstNonEmptyString(agent.AgentName, hop.SourceAgentID), hop.Rule.ListenPort))
	}
	finalAgent := agentMap[resolution.FinalAgentID]
	parts = append(parts, fmt.Sprintf("%s:%d", firstNonEmptyString(finalAgent.AgentName, resolution.FinalAgentID), resolution.FinalPort))
	return "HAProxy 入口 " + strings.Join(parts, " -> ")
}
