package model

import (
	"fmt"
	"slices"
	"strings"
)

const (
	AgentPurposeDomesticEntry = "domestic_entry"
	AgentPurposeIXRelay       = "ix_relay"
	AgentPurposeXrayLine      = "xray_line"
)

const CustomerRouteTypeIEPL = "iepl"

type AgentClassification struct {
	Purposes              []string `json:"purposes,omitempty"`
	CountryCode           string   `json:"country_code,omitempty"`
	City                  string   `json:"city,omitempty"`
	AssignmentPurposesSet bool     `json:"assignment_purposes_set,omitempty"`
	NetworkLines          []string `json:"network_lines,omitempty"`
}

func (cfg ManagedAgentConfig) NeedsRouteCheck() bool {
	return cfg.isPublicXrayLine() && !cfg.hasRecordedNetworkLines()
}

func (cfg ManagedAgentConfig) DefaultPingMonitorEnabled() bool {
	return cfg.isPublicXrayLine()
}

func (cfg ManagedAgentConfig) isPublicXrayLine() bool {
	classification := cfg.Entry.Classification
	if classification == nil || !slices.Contains(classification.Purposes, AgentPurposeXrayLine) ||
		slices.Contains(classification.Purposes, AgentPurposeDomesticEntry) {
		return false
	}
	hasDomesticEntryTag := slices.ContainsFunc(cfg.Tags, func(tag string) bool {
		return strings.TrimSpace(tag) == "国内入口"
	})
	return !hasDomesticEntryTag && cfg.Entry.Connection.PublicAccess != "none" &&
		!cfg.SkipsPublicNetworkChecks()
}

func (cfg ManagedAgentConfig) AllowsRouteRetry() bool {
	if !cfg.isPublicXrayLine() {
		return false
	}
	return !slices.ContainsFunc(cfg.Entry.Classification.Purposes, func(purpose string) bool {
		return purpose == "residential_exit" || purpose == "datacenter_exit"
	}) && !slices.ContainsFunc(cfg.Tags, func(tag string) bool {
		switch strings.TrimSpace(tag) {
		case "家宽", "家宽落地", "机房落地":
			return true
		default:
			return false
		}
	})
}

func (cfg ManagedAgentConfig) hasRecordedNetworkLines() bool {
	if classification := cfg.Entry.Classification; classification != nil && len(classification.NetworkLines) > 0 {
		return true
	}
	return slices.ContainsFunc(cfg.Tags, func(tag string) bool {
		switch strings.ToUpper(strings.Join(strings.Fields(tag), "")) {
		case "CN2", "CN2GIA", "CN2GT", "AS4809", "9929", "AS9929", "9929/10099", "CMIN2", "AS58807",
			"电信163", "163", "AS4134", "联通169", "169", "AS4837", "移动CMI", "CMI", "AS58453", "IEPL", "IPLC":
			return true
		default:
			return false
		}
	})
}

func (cfg ManagedAgentConfig) IsIXRelay() bool {
	return (cfg.Entry.Classification != nil && slices.Contains(cfg.Entry.Classification.Purposes, AgentPurposeIXRelay)) ||
		slices.ContainsFunc(cfg.Tags, func(tag string) bool {
			return strings.EqualFold(strings.TrimSpace(tag), "IX") || strings.TrimSpace(tag) == "IX 中转"
		})
}

func (cfg ManagedAgentConfig) SkipsPublicNetworkChecks() bool {
	connection := cfg.Entry.Connection
	return cfg.IsIXRelay() || connection.HasIX() && connection.PublicAccess == "none"
}

type AgentAssignmentRoles struct {
	Line    bool `json:"line"`
	Landing bool `json:"landing"`
}

func agentPurposeRole(purpose string) string {
	switch purpose {
	case AgentPurposeDomesticEntry, AgentPurposeIXRelay, "optimized_relay", AgentPurposeXrayLine:
		return AgentRoleLine
	case "residential_exit", "datacenter_exit":
		return AgentRoleLanding
	default:
		return ""
	}
}

func IsLegacyAgentRoleTag(tag string) bool {
	tag = strings.TrimSpace(tag)
	return tag == AgentRoleLine || tag == AgentRoleLanding
}

func WithoutLegacyAgentRoleTags(tags []string) []string {
	if !slices.ContainsFunc(tags, IsLegacyAgentRoleTag) {
		return tags
	}
	return slices.DeleteFunc(slices.Clone(tags), IsLegacyAgentRoleTag)
}

func (agent AgentRecord) AssignmentRoles() AgentAssignmentRoles {
	var roles AgentAssignmentRoles
	classification := agent.Config.Entry.Classification
	if classification != nil {
		for _, purpose := range classification.Purposes {
			switch agentPurposeRole(purpose) {
			case AgentRoleLine:
				roles.Line = true
			case AgentRoleLanding:
				roles.Landing = true
			}
		}
	}
	// Existing installations used role tags before purposes controlled authorization.
	if classification == nil || !classification.AssignmentPurposesSet {
		roles.Line = roles.Line || slices.Contains(agent.Tags, AgentRoleLine)
		roles.Landing = roles.Landing || slices.Contains(agent.Tags, AgentRoleLanding)
	}
	return roles
}

type AgentClassificationPatch struct {
	Purposes    *[]string `json:"purposes,omitempty"`
	PurposeMode string    `json:"purpose_mode,omitempty"`
	CountryCode *string   `json:"country_code,omitempty"`
	City        *string   `json:"city,omitempty"`
}

func (p AgentClassificationPatch) Apply(existing *AgentClassification) (*AgentClassification, error) {
	next := AgentClassification{}
	if existing != nil {
		next = *existing
	}
	if p.Purposes != nil {
		if p.PurposeMode != "" && p.PurposeMode != "replace" && p.PurposeMode != "add" && p.PurposeMode != "remove" {
			return nil, fmt.Errorf("unknown purpose change mode %q", p.PurposeMode)
		}
		for _, purpose := range *p.Purposes {
			if agentPurposeRole(purpose) == "" {
				return nil, fmt.Errorf("unknown Client purpose %q", purpose)
			}
		}
		switch p.PurposeMode {
		case "add":
			next.Purposes = append(slices.Clone(next.Purposes), (*p.Purposes)...)
		case "remove":
			next.Purposes = slices.DeleteFunc(slices.Clone(next.Purposes), func(purpose string) bool { return slices.Contains(*p.Purposes, purpose) })
		default:
			next.Purposes = slices.Clone(*p.Purposes)
		}
		slices.Sort(next.Purposes)
		next.Purposes = slices.Compact(next.Purposes)
		next.AssignmentPurposesSet = true
	}
	if p.CountryCode != nil {
		next.CountryCode = strings.ToUpper(strings.TrimSpace(*p.CountryCode))
		code := next.CountryCode
		if code != "" && (len(code) != 2 || code[0] < 'A' || code[0] > 'Z' || code[1] < 'A' || code[1] > 'Z') {
			return nil, fmt.Errorf("country code must contain two letters")
		}
	}
	if p.City != nil {
		next.City = strings.TrimSpace(*p.City)
		if len([]rune(next.City)) > 80 {
			return nil, fmt.Errorf("city must be at most 80 characters")
		}
	}
	return &next, nil
}

type CustomerRouteConfig struct {
	Name       string `json:"name,omitempty"`
	Type       string `json:"type,omitempty"`
	Visibility string `json:"visibility,omitempty"`
}

func (c CustomerRouteConfig) Normalize() CustomerRouteConfig {
	c.Name = strings.TrimSpace(c.Name)
	switch c.Type {
	case CustomerRouteTypeIEPL, "optimized", "standard":
	default:
		c.Type = ""
	}
	switch c.Visibility {
	case "public", "internal":
	default:
		c.Visibility = ""
	}
	return c
}
