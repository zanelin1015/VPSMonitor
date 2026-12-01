package panels

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

func (c *XUIClient) addRoutingRule(ctx context.Context, payload map[string]any) (map[string]any, error) {
	rule, err := payloadObject(payload, "rule")
	if err != nil {
		return nil, err
	}
	if stringFromMap(rule, "type") == "" {
		rule["type"] = "field"
	}
	if stringFromMap(rule, "outboundTag") == "" && stringFromMap(rule, "balancerTag") == "" {
		return nil, fmt.Errorf("rule.outboundTag or rule.balancerTag is required")
	}

	mutableConfig, err := c.getMutableXrayConfig(ctx)
	if err != nil {
		return nil, err
	}
	configJSON := mutableConfig.config
	routing := objectMap(configJSON["routing"])
	rules := objectSlice(routing["rules"])
	updated := false
	if existingIndex := findEquivalentRoutingRule(rules, rule); existingIndex >= 0 {
		rules[existingIndex] = rule
		rules = moveRoutingRuleToFront(rules, existingIndex)
		updated = true
	} else {
		rules = prependRoutingRule(rules, rule)
	}
	routing["rules"] = rules
	configJSON["routing"] = routing

	if err := c.updateMutableXrayConfig(ctx, mutableConfig); err != nil {
		return nil, err
	}
	if err := c.restartXrayService(ctx); err != nil {
		return nil, err
	}
	return map[string]any{
		"rule_index": 1,
		"updated":    updated,
		"restarted":  true,
	}, nil
}

func (c *XUIClient) upsertRoutingRule(ctx context.Context, payload map[string]any) (map[string]any, error) {
	rule, err := payloadObject(payload, "rule")
	if err != nil {
		return nil, err
	}
	if stringFromMap(rule, "type") == "" {
		rule["type"] = "field"
	}
	if stringFromMap(rule, "outboundTag") == "" && stringFromMap(rule, "balancerTag") == "" {
		return nil, fmt.Errorf("rule.outboundTag or rule.balancerTag is required")
	}

	mutableConfig, err := c.getMutableXrayConfig(ctx)
	if err != nil {
		return nil, err
	}
	configJSON := mutableConfig.config

	outboundResult := outboundUpsertResult{}
	if rawOutbound, ok := payload["outbound"]; ok && rawOutbound != nil {
		outbound, ok := rawOutbound.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("outbound must be an object")
		}
		requestedTag := stringFromMap(outbound, "tag")
		previousTag := firstNonEmptyString(
			stringFromMap(payload, "previous_outbound_tag"),
			stringFromMap(payload, "old_outbound_tag"),
		)
		removedPrevious := false
		renamingOutbound := previousTag != "" && requestedTag != "" && previousTag != requestedTag
		if renamingOutbound {
			removedPrevious = removeOutboundByTag(configJSON, previousTag)
		}
		outboundResult, err = upsertOutboundInConfig(configJSON, outbound, !renamingOutbound)
		if err != nil {
			return nil, err
		}
		if requestedTag != "" && outboundResult.Tag != "" && stringFromMap(rule, "outboundTag") == requestedTag {
			rule["outboundTag"] = outboundResult.Tag
		}
		if previousTag != "" && outboundResult.Tag != "" && previousTag != outboundResult.Tag {
			outboundResult.RemovedPrevious = removedPrevious || removeOutboundByTag(configJSON, previousTag)
			outboundResult.RoutingRefsUpdated = replaceRoutingOutboundTag(configJSON, previousTag, outboundResult.Tag)
		}
	}
	if outboundTag := stringFromMap(rule, "outboundTag"); outboundTag != "" {
		found := false
		for _, existing := range objectSlice(configJSON["outbounds"]) {
			if stringFromMap(existing, "tag") == outboundTag {
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("outbound tag not found: %s", outboundTag)
		}
	}

	routing := objectMap(configJSON["routing"])
	rules := objectSlice(routing["rules"])
	ruleIndex := intValue(payload["rule_index"])
	updated := false
	if ruleIndex > 0 {
		if ruleIndex > len(rules) {
			return nil, fmt.Errorf("routing rule index out of range: %d", ruleIndex)
		}
		rules[ruleIndex-1] = rule
		rules = moveRoutingRuleToFront(rules, ruleIndex-1)
		ruleIndex = 1
		updated = true
	} else if existingIndex := findEquivalentRoutingRule(rules, rule); existingIndex >= 0 {
		rules[existingIndex] = rule
		rules = moveRoutingRuleToFront(rules, existingIndex)
		ruleIndex = 1
		updated = true
	} else {
		rules = prependRoutingRule(rules, rule)
		ruleIndex = 1
	}
	routing["rules"] = rules
	configJSON["routing"] = routing

	if err := c.updateMutableXrayConfig(ctx, mutableConfig); err != nil {
		return nil, err
	}
	if err := c.restartXrayService(ctx); err != nil {
		return nil, err
	}
	return map[string]any{
		"rule_index":       ruleIndex,
		"updated":          updated,
		"outbound_added":   outboundResult.Added,
		"outbound_updated": outboundResult.Updated,
		"outbound_reused":  outboundResult.Reused,
		"outbound_removed": outboundResult.RemovedPrevious,
		"routing_refs":     outboundResult.RoutingRefsUpdated,
		"restarted":        true,
	}, nil
}

func prependRoutingRule(rules []map[string]any, rule map[string]any) []map[string]any {
	result := make([]map[string]any, 0, len(rules)+1)
	result = append(result, rule)
	result = append(result, rules...)
	return result
}

func moveRoutingRuleToFront(rules []map[string]any, index int) []map[string]any {
	if index <= 0 || index >= len(rules) {
		return rules
	}
	rule := rules[index]
	copy(rules[1:index+1], rules[0:index])
	rules[0] = rule
	return rules
}

func findEquivalentRoutingRule(rules []map[string]any, rule map[string]any) int {
	target := canonicalRoutingRule(rule)
	if target == "" {
		return -1
	}
	for index, existing := range rules {
		if canonicalRoutingRule(existing) == target {
			return index
		}
	}
	return -1
}

func canonicalRoutingRule(rule map[string]any) string {
	normalized := normalizeRoutingRuleForCompare(rule)
	body, err := json.Marshal(normalized)
	if err != nil {
		return ""
	}
	return string(body)
}

func normalizeRoutingRuleForCompare(rule map[string]any) map[string]any {
	normalized := make(map[string]any, len(rule)+1)
	hasType := false
	for key, value := range rule {
		if key == "type" {
			hasType = true
			if strings.TrimSpace(stringValue(value)) == "" {
				normalized[key] = "field"
				continue
			}
		}
		normalized[key] = normalizeRoutingRuleValue(value)
	}
	if !hasType {
		normalized["type"] = "field"
	}
	return normalized
}

func normalizeRoutingRuleValue(value any) any {
	return normalizeXUIConfigValue(value)
}

func normalizeXUIConfigValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		result := make(map[string]any, len(typed))
		for key, item := range typed {
			result[key] = normalizeXUIConfigValue(item)
		}
		return result
	case []any:
		result := make([]any, 0, len(typed))
		for _, item := range typed {
			result = append(result, normalizeXUIConfigValue(item))
		}
		return result
	case []map[string]any:
		result := make([]any, 0, len(typed))
		for _, item := range typed {
			result = append(result, normalizeXUIConfigValue(item))
		}
		return result
	case []string:
		result := make([]any, 0, len(typed))
		for _, item := range typed {
			result = append(result, item)
		}
		return result
	default:
		return typed
	}
}

func replaceRoutingOutboundTag(configJSON map[string]any, oldTag string, newTag string) int {
	oldTag = strings.TrimSpace(oldTag)
	newTag = strings.TrimSpace(newTag)
	if oldTag == "" || newTag == "" || oldTag == newTag {
		return 0
	}
	routing := objectMap(configJSON["routing"])
	rules := objectSlice(routing["rules"])
	updated := 0
	for _, rule := range rules {
		if strings.TrimSpace(stringFromMap(rule, "outboundTag")) == oldTag {
			rule["outboundTag"] = newTag
			updated++
		}
	}
	if updated > 0 {
		routing["rules"] = rules
		configJSON["routing"] = routing
	}
	return updated
}

func removeRoutingUser(configJSON map[string]any, email string) int {
	email = strings.TrimSpace(email)
	if email == "" {
		return 0
	}
	routing := objectMap(configJSON["routing"])
	rules := objectSlice(routing["rules"])
	if len(rules) == 0 {
		return 0
	}
	filtered := make([]map[string]any, 0, len(rules))
	updated := 0
	for _, rule := range rules {
		users := stringListValue(rule["user"])
		if len(users) == 0 {
			filtered = append(filtered, rule)
			continue
		}
		remaining := make([]string, 0, len(users))
		removed := false
		for _, user := range users {
			if strings.TrimSpace(user) == email {
				removed = true
				continue
			}
			remaining = append(remaining, user)
		}
		if !removed {
			filtered = append(filtered, rule)
			continue
		}
		updated++
		if len(remaining) > 0 {
			rule["user"] = remaining
			filtered = append(filtered, rule)
			continue
		}
		delete(rule, "user")
		if routingRuleHasMatcher(rule) {
			filtered = append(filtered, rule)
		}
	}
	if updated > 0 {
		routing["rules"] = filtered
		configJSON["routing"] = routing
	}
	return updated
}

func routingRuleHasMatcher(rule map[string]any) bool {
	for _, key := range []string{"inboundTag", "domain", "ip", "port", "sourcePort", "sourceIP", "network", "protocol"} {
		if len(stringListValue(rule[key])) > 0 || strings.TrimSpace(stringValue(rule[key])) != "" {
			return true
		}
	}
	return false
}

func stringListValue(raw any) []string {
	switch value := raw.(type) {
	case []string:
		return append([]string(nil), value...)
	case []any:
		result := make([]string, 0, len(value))
		for _, item := range value {
			if text := strings.TrimSpace(stringValue(item)); text != "" {
				result = append(result, text)
			}
		}
		return result
	case string:
		if strings.TrimSpace(value) == "" {
			return nil
		}
		return []string{strings.TrimSpace(value)}
	default:
		return nil
	}
}

func (c *XUIClient) removeRoutingUserReferences(ctx context.Context, email string) (int, error) {
	if strings.TrimSpace(email) == "" {
		return 0, nil
	}
	mutableConfig, err := c.getMutableXrayConfig(ctx)
	if err != nil {
		return 0, err
	}
	updated := removeRoutingUser(mutableConfig.config, email)
	if updated == 0 {
		return 0, nil
	}
	if err := c.updateMutableXrayConfig(ctx, mutableConfig); err != nil {
		return 0, err
	}
	return updated, nil
}
