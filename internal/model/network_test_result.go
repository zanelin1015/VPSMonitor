package model

import "time"

type AgentNetworkTest struct {
	Target        string                 `json:"target"`
	StartedAt     time.Time              `json:"started_at"`
	CompletedAt   *time.Time             `json:"completed_at,omitempty"`
	IncludeReturn bool                   `json:"include_return"`
	Results       []AgentNetworkTestPath `json:"results,omitempty"`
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
	Error     string                `json:"error,omitempty"`
}

type AgentNetworkStats struct {
	AverageMS *float64 `json:"average_ms,omitempty"`
	Loss      float64  `json:"loss"`
}

type AgentNetworkTestHop struct {
	IP  string `json:"ip"`
	ASN int    `json:"asn,omitempty"`
}
