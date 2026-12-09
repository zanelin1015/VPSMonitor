package model

import "time"

type AgentNetworkTest struct {
	IPVersion      int                    `json:"ip_version,omitempty"`
	Target         string                 `json:"target"`
	StartedAt      time.Time              `json:"started_at"`
	CompletedAt    *time.Time             `json:"completed_at,omitempty"`
	RetryStartedAt *time.Time             `json:"retry_started_at,omitempty"`
	IncludeReturn  bool                   `json:"include_return"`
	Results        []AgentNetworkTestPath `json:"results,omitempty"`
	Outcome        string                 `json:"outcome,omitempty"`
	Issues         []string               `json:"issues,omitempty"`
	LastRetry      *AgentNetworkRetry     `json:"last_retry,omitempty"`
}

func AgentRouteTestKind(ipVersion int) string {
	if ipVersion == 6 {
		return "route6"
	}
	return "route"
}

type AgentNetworkRetry struct {
	Checked  int                        `json:"checked"`
	Failures []AgentNetworkRetryFailure `json:"failures,omitempty"`
}

type AgentNetworkRetryFailure struct {
	Carrier          string `json:"carrier"`
	Direction        string `json:"direction"`
	Reason           string `json:"reason"`
	KeptPreviousLine bool   `json:"kept_previous_line,omitempty"`
}

type AgentNetworkTestPath struct {
	Carrier   string                `json:"carrier"`
	Direction string                `json:"direction"`
	City      string                `json:"city,omitempty"`
	SourceASN int                   `json:"source_asn,omitempty"`
	Target    string                `json:"target,omitempty"`
	Stats     *AgentNetworkStats    `json:"stats,omitempty"`
	Hops      []AgentNetworkTestHop `json:"hops,omitempty"`
	RouteType string                `json:"route_type,omitempty"`
	Lines     []string              `json:"lines,omitempty"`
	Status    string                `json:"status,omitempty"`
	Error     string                `json:"error,omitempty"`
}

type AgentRoutePathSummary struct {
	IPVersion int      `json:"ip_version,omitempty"`
	Carrier   string   `json:"carrier"`
	Direction string   `json:"direction"`
	Lines     []string `json:"lines,omitempty"`
	Status    string   `json:"status"`
}

type AgentNetworkStats struct {
	AverageMS *float64 `json:"average_ms,omitempty"`
	Loss      float64  `json:"loss"`
}

type AgentNetworkTestHop struct {
	IP  string `json:"ip"`
	ASN int    `json:"asn,omitempty"`
}

const MaxAgentPingSamples = 60

type AgentPingSample struct {
	CollectedAt time.Time              `json:"collected_at"`
	Target      string                 `json:"target"`
	Results     []AgentNetworkTestPath `json:"results"`
}
