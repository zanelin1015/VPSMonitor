package model

import "time"

type CustomerUser struct {
	ID          int64     `json:"id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name,omitempty"`
	OwnerType   string    `json:"owner_type,omitempty"`
	OwnerID     int64     `json:"owner_id,omitempty"`
	Enabled     bool      `json:"enabled"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type CustomerSession struct {
	CustomerID int64     `json:"customer_id"`
	CreatedAt  time.Time `json:"created_at"`
	ExpiresAt  time.Time `json:"expires_at"`
}

type CustomerLoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type CustomerLoginResponse struct {
	User CustomerUser `json:"user"`
}

// CustomerBilling dates use the Beijing finance calendar. ExpireDate is exclusive.
type CustomerBilling struct {
	Mode       string  `json:"mode"`
	Amount     float64 `json:"amount,omitempty"`
	Currency   string  `json:"currency,omitempty"`
	Cycle      string  `json:"cycle,omitempty"`
	StartDate  string  `json:"start_date,omitempty"`
	ExpireDate string  `json:"expire_date,omitempty"`
}

type CustomerAccountRequest struct {
	Billing           *CustomerBilling `json:"billing,omitempty"`
	Username          string           `json:"username"`
	Password          string           `json:"password,omitempty"`
	DisplayName       string           `json:"display_name,omitempty"`
	Enabled           *bool            `json:"enabled,omitempty"`
	FrontProxyNodeIDs []int64          `json:"front_proxy_node_ids,omitempty"`
	// Nil preserves ownership on update; zero assigns the root admin.
	OwnerAreaManagerID *int64 `json:"owner_area_manager_id,omitempty"`
}

type CustomerAssignment struct {
	ID               int64                `json:"id"`
	CustomerID       int64                `json:"customer_id"`
	AgentID          string               `json:"agent_id"`
	InboundID        int                  `json:"inbound_id"`
	InboundTag       string               `json:"inbound_tag,omitempty"`
	ClientID         string               `json:"client_id,omitempty"`
	ClientEmail      string               `json:"client_email,omitempty"`
	PriceMode        string               `json:"price_mode,omitempty"`
	RevenueAmount    *float64             `json:"revenue_amount,omitempty"`
	RevenueCurrency  string               `json:"revenue_currency,omitempty"`
	RevenueCycle     string               `json:"revenue_cycle,omitempty"`
	PublicClientName string               `json:"public_client_name,omitempty"`
	Remark           string               `json:"remark,omitempty"`
	Enabled          bool                 `json:"enabled"`
	FrontProxies     []FrontProxyNodeView `json:"front_proxies,omitempty"`
	CreatedAt        time.Time            `json:"created_at"`
	UpdatedAt        time.Time            `json:"updated_at"`
}

type CustomerAssignmentRequest struct {
	AgentID           string   `json:"agent_id"`
	InboundID         int      `json:"inbound_id"`
	InboundTag        string   `json:"inbound_tag,omitempty"`
	ClientID          string   `json:"client_id,omitempty"`
	ClientEmail       string   `json:"client_email,omitempty"`
	PublicClientName  string   `json:"public_client_name,omitempty"`
	PriceMode         string   `json:"price_mode,omitempty"`
	RevenueAmount     *float64 `json:"revenue_amount,omitempty"`
	RevenueCurrency   string   `json:"revenue_currency,omitempty"`
	RevenueCycle      string   `json:"revenue_cycle,omitempty"`
	Enabled           *bool    `json:"enabled,omitempty"`
	FrontProxyNodeIDs []int64  `json:"front_proxy_node_ids,omitempty"`
}

type CustomerAssignmentSourceView struct {
	AgentID   string `json:"agent_id"`
	AgentName string `json:"agent_name,omitempty"`
}

type CustomerAdminView struct {
	Billing *CustomerBilling `json:"billing,omitempty"`
	CustomerUser
	Assignments  []CustomerAssignment `json:"assignments"`
	FrontProxies []FrontProxyNodeView `json:"front_proxies,omitempty"`
}

type CustomerRemarkRequest struct {
	Remark string `json:"remark"`
}

type CustomerPasswordUpdateRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

type CustomerLinkStep struct {
	Role        string `json:"role"`
	Label       string `json:"label"`
	CountryCode string `json:"country_code,omitempty"`
	CountryName string `json:"country_name,omitempty"`
	ExitIP      string `json:"exit_ip,omitempty"`
}

type CustomerEntranceIXPath struct {
	Role  string   `json:"role"`
	Names []string `json:"names"`
}

type CustomerLinkEntrance struct {
	AssignmentID          int64                    `json:"assignment_id"`
	Name                  string                   `json:"name"`
	RouteType             string                   `json:"route_type,omitempty"`
	Status                string                   `json:"status"`
	ImportURL             string                   `json:"import_url,omitempty"`
	ShadowrocketImportURL string                   `json:"shadowrocket_import_url,omitempty"`
	IXPaths               []CustomerEntranceIXPath `json:"ix_paths,omitempty"`
	IEPLEntry             string                   `json:"-"`
	IEPLExit              string                   `json:"-"`
}

// CustomerTrafficSource identifies the real Xray account behind an authorization.
type CustomerTrafficSource struct {
	AssignmentID int64  `json:"assignment_id"`
	AgentID      string `json:"agent_id"`
	InboundID    int    `json:"inbound_id"`
	ClientID     string `json:"client_id"`
	Email        string `json:"client_email"`
}

type CustomerLinkView struct {
	Entrances             []CustomerLinkEntrance   `json:"entrances,omitempty"`
	RouteType             string                   `json:"route_type,omitempty"`
	TrafficReportedAt     *time.Time               `json:"traffic_reported_at,omitempty"`
	TrafficSource         *CustomerTrafficSource   `json:"-"`
	AssignmentID          int64                    `json:"assignment_id"`
	EntryClientName       string                   `json:"entry_client_name"`
	InboundTag            string                   `json:"inbound_tag,omitempty"`
	ClientEmail           string                   `json:"client_email,omitempty"`
	ClientRemark          string                   `json:"client_remark,omitempty"`
	ImportName            string                   `json:"import_name,omitempty"`
	ImportURL             string                   `json:"import_url,omitempty"`
	ShadowrocketImportURL string                   `json:"shadowrocket_import_url,omitempty"`
	Remark                string                   `json:"remark,omitempty"`
	Summary               string                   `json:"summary"`
	ExitCountryCode       string                   `json:"exit_country_code,omitempty"`
	ExitCountryName       string                   `json:"exit_country_name,omitempty"`
	ExitType              string                   `json:"exit_type,omitempty"`
	ExitIP                string                   `json:"exit_ip,omitempty"`
	Resolved              bool                     `json:"resolved"`
	UnresolvedReason      string                   `json:"unresolved_reason,omitempty"`
	RevenueAmount         *float64                 `json:"revenue_amount,omitempty"`
	RevenueCurrency       string                   `json:"revenue_currency,omitempty"`
	RevenueCycle          string                   `json:"revenue_cycle,omitempty"`
	TrafficMultiplier     float64                  `json:"traffic_multiplier,omitempty"`
	TrafficUploadBytes    int64                    `json:"traffic_upload_bytes,omitempty"`
	TrafficDownloadBytes  int64                    `json:"traffic_download_bytes,omitempty"`
	TrafficUsedBytes      int64                    `json:"traffic_used_bytes,omitempty"`
	TrafficLimitBytes     int64                    `json:"traffic_limit_bytes,omitempty"`
	TrafficReset          string                   `json:"traffic_reset,omitempty"`
	TrafficResetDay       int                      `json:"traffic_reset_day,omitempty"`
	TrafficResetSupported bool                     `json:"traffic_reset_supported,omitempty"`
	NodeExpireTime        int64                    `json:"node_expire_time,omitempty"`
	XrayExpireTime        int64                    `json:"xray_expire_time,omitempty"`
	StartTime             int64                    `json:"start_time,omitempty"`
	ExpireTime            int64                    `json:"expire_time,omitempty"`
	ExpireCycle           string                   `json:"expire_cycle,omitempty"`
	ExpireAutoRenew       bool                     `json:"expire_auto_renew,omitempty"`
	Steps                 []CustomerLinkStep       `json:"steps"`
	FrontProxies          []CustomerLinkFrontProxy `json:"front_proxies,omitempty"`
	UpdatedAt             time.Time                `json:"updated_at"`
	// XrayVersion belongs to the client-facing Xray inbound, including when
	// its address is rewritten to a Realm/HAProxy entry. It is server-only
	// metadata for choosing compatible client-specific REALITY exports.
	XrayVersion string `json:"-"`
}

// CustomerTrafficDailyUsage is the raw per-assignment delta collected from
// the X-UI client counters. The server applies the assignment multiplier when
// building the customer-facing response.
type CustomerTrafficDailyUsage struct {
	AssignmentID  int64  `json:"assignment_id"`
	Date          string `json:"date"`
	UploadBytes   uint64 `json:"upload_bytes"`
	DownloadBytes uint64 `json:"download_bytes"`
}

type CustomerDailyLinkUsage struct {
	AssignmentID  int64  `json:"assignment_id"`
	UploadBytes   uint64 `json:"upload_bytes"`
	DownloadBytes uint64 `json:"download_bytes"`
	TotalBytes    uint64 `json:"total_bytes"`
	CountedBytes  uint64 `json:"counted_bytes"`
}

type CustomerDailyUsage struct {
	Date          string                   `json:"date"`
	UploadBytes   uint64                   `json:"upload_bytes"`
	DownloadBytes uint64                   `json:"download_bytes"`
	TotalBytes    uint64                   `json:"total_bytes"`
	CountedBytes  uint64                   `json:"counted_bytes"`
	Links         []CustomerDailyLinkUsage `json:"links,omitempty"`
}

type CustomerTrafficRecord struct {
	RecordedAt    time.Time `json:"recorded_at"`
	UploadBytes   uint64    `json:"upload_bytes"`
	DownloadBytes uint64    `json:"download_bytes"`
	TotalBytes    uint64    `json:"total_bytes"`
}

type CustomerUsageResponse struct {
	GeneratedAt       time.Time               `json:"generated_at"`
	RangeStart        time.Time               `json:"range_start"`
	RangeEnd          time.Time               `json:"range_end"`
	UploadBytes       uint64                  `json:"upload_bytes"`
	DownloadBytes     uint64                  `json:"download_bytes"`
	RawTotalBytes     uint64                  `json:"raw_total_bytes"`
	CountedTotalBytes uint64                  `json:"counted_total_bytes"`
	QuotaBytes        uint64                  `json:"quota_bytes"`
	RemainingBytes    uint64                  `json:"remaining_bytes"`
	Unlimited         bool                    `json:"unlimited"`
	Daily             []CustomerDailyUsage    `json:"daily"`
	Records           []CustomerTrafficRecord `json:"records,omitempty"`
}

type CustomerLinkFrontProxy struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Protocol string `json:"protocol,omitempty"`
	ShareURL string `json:"-"`
}

type CustomerOverviewResponse struct {
	Billing               *CustomerBilling       `json:"billing,omitempty"`
	User                  CustomerUser           `json:"user"`
	GeneratedAt           time.Time              `json:"generated_at"`
	ClashSubscriptionURL  string                 `json:"clash_subscription_url,omitempty"`
	MihomoSubscriptionURL string                 `json:"mihomo_subscription_url,omitempty"`
	Announcements         []CustomerAnnouncement `json:"announcements,omitempty"`
	ReadAnnouncementIDs   []string               `json:"read_announcement_ids,omitempty"`
	Links                 []CustomerLinkView     `json:"links"`
	SubscriptionLinks     []CustomerLinkView     `json:"-"`
}

type CustomerAnnouncementReadRequest struct {
	AnnouncementIDs []string `json:"announcement_ids"`
}

type CustomerSubscriptionURLResponse struct {
	ClashSubscriptionURL  string `json:"clash_subscription_url"`
	MihomoSubscriptionURL string `json:"mihomo_subscription_url"`
}

type CustomerBillingDiagnostic struct {
	AssignmentID       int64    `json:"assignment_id"`
	CustomerID         int64    `json:"customer_id"`
	CustomerName       string   `json:"customer_name,omitempty"`
	AgentID            string   `json:"agent_id"`
	InboundID          int      `json:"inbound_id"`
	InboundTag         string   `json:"inbound_tag,omitempty"`
	ClientID           string   `json:"client_id,omitempty"`
	ClientEmail        string   `json:"client_email,omitempty"`
	Status             string   `json:"status"`
	Message            string   `json:"message"`
	CurrentClientID    string   `json:"current_client_id,omitempty"`
	CurrentClientEmail string   `json:"current_client_email,omitempty"`
	CurrentClientName  string   `json:"current_client_name,omitempty"`
	CanRebind          bool     `json:"can_rebind"`
	PriceMode          string   `json:"price_mode,omitempty"`
	RevenueAmount      *float64 `json:"revenue_amount,omitempty"`
	RevenueCurrency    string   `json:"revenue_currency,omitempty"`
	RevenueCycle       string   `json:"revenue_cycle,omitempty"`
}

type CustomerBillingReconciliationResponse struct {
	Items    []CustomerBillingDiagnostic `json:"items"`
	Matched  int                         `json:"matched"`
	Legacy   int                         `json:"legacy"`
	Mismatch int                         `json:"mismatch"`
	Missing  int                         `json:"missing"`
}

type CustomerBillingRebindRequest struct {
	ClientID    string `json:"client_id"`
	ClientEmail string `json:"client_email,omitempty"`
	InboundTag  string `json:"inbound_tag,omitempty"`
}
