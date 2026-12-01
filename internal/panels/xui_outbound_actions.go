package panels

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

func (c *XUIClient) addOutbound(ctx context.Context, payload map[string]any) (map[string]any, error) {
	outbound, err := payloadObject(payload, "outbound")
	if err != nil {
		return nil, err
	}
	tag := stringFromMap(outbound, "tag")
	if tag == "" {
		return nil, fmt.Errorf("outbound.tag is required")
	}
	if err := validateOutboundConfig(outbound); err != nil {
		return nil, err
	}

	mutableConfig, err := c.getMutableXrayConfig(ctx)
	if err != nil {
		return nil, err
	}
	configJSON := mutableConfig.config
	previousTag := firstNonEmptyString(
		stringFromMap(payload, "previous_outbound_tag"),
		stringFromMap(payload, "old_outbound_tag"),
	)
	removedPrevious := false
	renamingOutbound := previousTag != "" && tag != "" && previousTag != tag
	if renamingOutbound {
		removedPrevious = removeOutboundByTag(configJSON, previousTag)
	}
	outboundResult, err := upsertOutboundInConfig(configJSON, outbound, !renamingOutbound)
	if err != nil {
		return nil, err
	}
	if previousTag != "" && outboundResult.Tag != "" && previousTag != outboundResult.Tag {
		outboundResult.RemovedPrevious = removedPrevious || removeOutboundByTag(configJSON, previousTag)
		outboundResult.RoutingRefsUpdated = replaceRoutingOutboundTag(configJSON, previousTag, outboundResult.Tag)
	}

	if err := c.updateMutableXrayConfig(ctx, mutableConfig); err != nil {
		return nil, err
	}
	if err := c.restartXrayService(ctx); err != nil {
		return nil, err
	}
	return map[string]any{
		"outbound_tag":     outboundResult.Tag,
		"outbound_added":   outboundResult.Added,
		"outbound_updated": outboundResult.Updated,
		"outbound_reused":  outboundResult.Reused,
		"outbound_removed": outboundResult.RemovedPrevious,
		"routing_refs":     outboundResult.RoutingRefsUpdated,
		"restarted":        true,
	}, nil
}

type outboundUpsertResult struct {
	Tag                string
	Added              bool
	Updated            bool
	Reused             bool
	RoutingRefsUpdated int
	RemovedPrevious    bool
}

func upsertOutboundInConfig(configJSON map[string]any, outbound map[string]any, reuseEquivalent ...bool) (outboundUpsertResult, error) {
	normalizeOutboundForXUI(outbound)
	tag := stringFromMap(outbound, "tag")
	if tag == "" {
		return outboundUpsertResult{}, fmt.Errorf("outbound.tag is required")
	}
	if err := validateOutboundConfig(outbound); err != nil {
		return outboundUpsertResult{}, err
	}

	outbounds := objectSlice(configJSON["outbounds"])
	for index, existing := range outbounds {
		if stringFromMap(existing, "tag") == tag {
			outbounds[index] = outbound
			configJSON["outbounds"] = outbounds
			return outboundUpsertResult{Tag: tag, Updated: true}, nil
		}
	}
	allowEquivalentReuse := true
	if len(reuseEquivalent) > 0 {
		allowEquivalentReuse = reuseEquivalent[0]
	}
	if allowEquivalentReuse {
		if existingIndex := findEquivalentOutbound(outbounds, outbound); existingIndex >= 0 {
			existingTag := stringFromMap(outbounds[existingIndex], "tag")
			if existingTag == "" {
				existingTag = tag
			}
			return outboundUpsertResult{Tag: existingTag, Reused: true}, nil
		}
	}
	configJSON["outbounds"] = append(outbounds, outbound)
	return outboundUpsertResult{Tag: tag, Added: true}, nil
}

func removeOutboundByTag(configJSON map[string]any, tag string) bool {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return false
	}
	outbounds := objectSlice(configJSON["outbounds"])
	filtered := make([]map[string]any, 0, len(outbounds))
	removed := false
	for _, outbound := range outbounds {
		if strings.TrimSpace(stringFromMap(outbound, "tag")) == tag {
			removed = true
			continue
		}
		filtered = append(filtered, outbound)
	}
	if removed {
		configJSON["outbounds"] = filtered
	}
	return removed
}

func findEquivalentOutbound(outbounds []map[string]any, outbound map[string]any) int {
	target := canonicalOutbound(outbound)
	if target == "" {
		return -1
	}
	for index, existing := range outbounds {
		if canonicalOutbound(existing) == target {
			return index
		}
	}
	return -1
}

func canonicalOutbound(outbound map[string]any) string {
	normalized := make(map[string]any, len(outbound))
	for key, value := range outbound {
		if key == "tag" {
			continue
		}
		normalized[key] = normalizeXUIConfigValue(value)
	}
	body, err := json.Marshal(normalized)
	if err != nil {
		return ""
	}
	return string(body)
}
