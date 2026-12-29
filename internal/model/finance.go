package model

// ClientServicePeriod records a charge for a specific service interval. EndTime
// is exclusive. Both timestamps are Unix milliseconds.
type ClientServicePeriod struct {
	Source     string                `json:"source,omitempty"`
	ID         int64                 `json:"id"`
	AgentID    string                `json:"agent_id"`
	AgentName  string                `json:"agent_name"`
	AgentTags  []string              `json:"agent_tags,omitempty"`
	ClientID   string                `json:"client_id,omitempty"`
	InboundID  int                   `json:"inbound_id"`
	InboundTag string                `json:"inbound_tag,omitempty"`
	Email      string                `json:"email"`
	StartTime  int64                 `json:"start_time"`
	EndTime    int64                 `json:"end_time"`
	Cycle      string                `json:"cycle"`
	Charges    []ClientServiceCharge `json:"charges"`
}

type ClientServiceCharge struct {
	Source       string  `json:"source,omitempty"`
	Amount       float64 `json:"amount"`
	Currency     string  `json:"currency"`
	PriceAmount  float64 `json:"price_amount,omitempty"`
	PriceCycle   string  `json:"price_cycle,omitempty"`
	CustomerID   int64   `json:"customer_id,omitempty"`
	CustomerName string  `json:"customer_name,omitempty"`
	Override     bool    `json:"override,omitempty"`
}
