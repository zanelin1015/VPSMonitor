import type { AgentRoutePathSummary } from './lib/networkProbe'

export interface VPSSummary {
  hostname?: string
  observed_ip?: string
  server_seen_ip?: string
  public_ipv4?: string
  public_ipv6?: string
  cpu?: number
  mem_used?: number
  mem_total?: number
  disk_used?: number
  disk_total?: number
  net_traffic_sent?: number
  net_traffic_recv?: number
  net_traffic_total?: number
  net_io_up?: number
  net_io_down?: number
  xray_state?: string
  inbound_count?: number
  outbound_count?: number
  routing_rule_count?: number
  last_collection_err?: string
}

export interface AgentListItem {
  agent_id: string
  agent_name?: string
  customer_display_name?: string
  client_version?: string
  client_os?: string
  client_arch?: string
  system_version?: string
  sort_order?: number
  tags?: string[]
  renewal?: VPSRenewalConfig
  entry?: AgentEntryConfig
  reported_at?: string
  realtime_at?: string
  registered_at?: string
  updated_at?: string
  last_seen_at?: string
  has_config: boolean
  summary: VPSSummary
  realm?: RealmSnapshot
  haproxy?: HAProxySnapshot
  network_policy?: NetworkPolicySnapshot
  geo?: IPGeoView
  finance_clients?: FinanceClientView[]
  finance_clients_ready?: boolean
  line_entry?: boolean
}

export interface AgentReplacementResult {
  status: string
  source_agent_id: string
  replacement_agent_id: string
  area_manager_agents_migrated: number
  area_manager_tags_migrated: number
  area_assignments_migrated: number
  customer_assignments_migrated: number
  outbound_grants_migrated: number
  realm_references_updated: number
  haproxy_references_updated: number
  updated_config_agent_ids: string[]
  config_apply_sent_agent_ids?: string[]
}

export interface FinanceClientView {
  client_id?: string
  inbound_id: number
  inbound_tag?: string
  inbound_remark?: string
  node_enabled?: boolean
  email?: string
  comment?: string
  enabled: boolean
  expiry_time?: number
}

export interface ClientServicePeriod {
  id: number
  source?: 'customer_total' | string
  agent_id: string
  agent_name: string
  agent_tags?: string[]
  client_id?: string
  inbound_id: number
  inbound_tag?: string
  email: string
  start_time: number
  end_time: number
  cycle: NonNullable<XUIClientBillingConfig['revenue_cycle']>
  charges: {
    amount: number
    currency: string
    price_amount?: number
    price_cycle?: NonNullable<XUIClientBillingConfig['revenue_cycle']>
    customer_id?: number
    customer_name?: string
    override?: boolean
    source?: 'customer_total' | string
  }[]
}

export interface AgentLogEntry {
  time: string
  level?: string
  source?: string
  message: string
}

export interface AgentLogsResponse {
  agent_id: string
  reported_at?: string
  last_collection_err?: string
  logs: AgentLogEntry[]
}

export interface VPSRenewalConfig {
  enabled?: boolean
  start_date?: string
  expire_date?: string
  cycle?: 'week' | 'month' | 'quarter' | 'semiannual' | 'year' | ''
  auto_renew?: boolean
  cost_amount?: number
  cost_currency?: string
  cost_cycle?: 'month' | 'quarter' | 'semiannual' | 'year' | ''
  client_billings?: XUIClientBillingConfig[]
  traffic_limit_bytes?: number
  traffic_accounting_mode?: 'bidirectional' | 'single_direction' | ''
  bandwidth_mbps?: number
  traffic_baseline_bytes?: number
  traffic_sent_baseline_bytes?: number
  traffic_recv_baseline_bytes?: number
  traffic_baseline_period_start?: string
}

export interface XUIClientBillingConfig {
  client_id?: string
  inbound_id?: number
  inbound_tag?: string
  email?: string
  traffic_multiplier?: number
  revenue_amount?: number
  revenue_currency?: 'CNY' | 'USDT' | ''
  revenue_cycle?: 'month' | 'quarter' | 'semiannual' | 'year' | ''
  start_time?: number
  expire_time?: number
  expire_cycle?: 'month' | 'quarter' | 'semiannual' | 'year' | ''
  expire_auto_renew?: boolean
}

export interface XUIConfig {
  enabled: boolean
  base_url?: string
  db_path?: string
  username?: string
  password?: string
  api_token?: string
  two_factor_code?: string
  skip_tls_verify: boolean
  auto_install?: boolean
  install_script_url?: string
  panel_port?: number
  web_path?: string
  access_log_enabled?: boolean
  access_log_path?: string
  access_log_retention_days?: number
}

export interface AccessLogEntry {
  id?: number
  agent_id: string
  agent_name?: string
  inbound_id?: number
  inbound_tag?: string
  client_email?: string
  client_id?: string
  source_ip?: string
  source_port?: number
  target_host?: string
  target_ip?: string
  target_port?: number
  network?: string
  protocol?: string
  outbound_tag?: string
  upload_bytes?: number
  download_bytes?: number
  duration_ms?: number
  raw_summary?: string
  started_at?: string
  ended_at?: string
  created_at?: string
}

export interface AccessLogListResponse {
  items: AccessLogEntry[]
  total: number
}

export interface ManagedAgentConfig {
  agent_id?: string
  agent_name?: string
  customer_display_name?: string
  sort_order?: number
  tags?: string[]
  features?: AgentFeatureConfig
  renewal?: VPSRenewalConfig
  entry?: AgentEntryConfig
  xui: XUIConfig
}

export interface AgentFeatureConfig {
  xui?: boolean
  realm?: boolean
  haproxy?: boolean
  nat?: boolean
  port_policy?: boolean
}

export interface AgentEntryConfig {
  classification?: AgentClassification
  connection?: EntryConnectionConfig
  addresses?: string[]
  import_domain?: string
  mappings?: AgentEntryMapping[]
  network_policy?: NetworkPolicyConfig
  port_forwarding?: RealmForwardConfig
  haproxy?: HAProxyConfig
}

export interface AgentClassification {
  purposes?: string[]
  country_code?: string
  city?: string
  network_lines?: string[]
}

export interface CustomerRouteConfig {
  name?: string
  type?: 'iepl' | 'optimized' | 'standard'
  visibility?: 'public' | 'internal'
}

export interface AgentEntryMapping {
  use_for_export?: boolean
  scope?: 'public' | 'ix' | 'docker'
  target_type?: 'xui' | 'realm' | 'haproxy'
  target_id?: string
  host_port?: number
  transport?: 'tcp' | 'udp' | 'both'
  default_export?: boolean
  address?: string
  external_port?: number
  internal_port?: number
  protocol?: string
  note?: string
}

export interface EntryConnectionConfig {
  deployment?: 'native' | 'docker'
  docker_network?: 'host' | 'bridge'
  public_access?: 'none' | 'direct' | 'nat' | 'cnix'
  public_address?: string
  ix_enabled?: boolean
  ix_internal_address?: string
}

export interface EntryEndpoint {
  address?: string
  port?: number
  internal_port?: number
  host_port?: number
  transport?: string
  mapped?: boolean
  error?: string
}

export interface NetworkPolicyConfig {
  enabled?: boolean
  interface?: string
  firewall_backend?: 'auto' | 'ufw' | 'iptables' | 'none' | string
  rate_limit_backend?: 'auto' | 'tc' | 'none' | string
  rules?: NetworkPortPolicyRule[]
}

export interface NetworkPortPolicyRule {
  id?: string
  name?: string
  enabled?: boolean
  port?: number
  protocol?: 'tcp' | 'udp' | 'both' | string
  rate_limit_mbps?: number
  whitelist_ips?: string[]
}

export interface NetworkPolicySnapshot {
  collected_at?: string
  interface?: string
  firewall_backend?: string
  rate_limit_backend?: string
  error?: string
  rules?: NetworkPortPolicyRule[]
}

export interface RealmSnapshot {
  traffic?: RealmTrafficSnapshot
  running?: boolean
  config_path?: string
  service_name?: string
  binary_path?: string
  collected_at?: string
  error?: string
  rules?: RealmForwardRule[]
}

export interface RealmForwardConfig {
  traffic_enabled?: boolean
  enabled?: boolean
  backend?: 'realm' | 'none' | string
  binary_path?: string
  config_path?: string
  service_name?: string
  log_level?: 'trace' | 'debug' | 'info' | 'warn' | 'error' | string
  rules?: RealmForwardRule[]
}

export interface RealmForwardRule {
  customer_route?: CustomerRouteConfig
  id?: string
  name?: string
  enabled?: boolean
  listen_address?: string
  listen_port?: number
  target_agent_id?: string
  target_address?: string
  target_port?: number
  target_port_mode?: 'auto' | 'custom'
  network?: 'tcp' | 'udp' | 'both' | string
  note?: string
}

export interface RealmTrafficSnapshot {
  enabled: boolean
  backend?: string
  collected_at: string
  error?: string
}

export interface RealmTrafficUsage {
  key: string
  rule_id: string
  name?: string
  listen_address: string
  listen_port: number
  network: string
  upload_bytes: number
  download_bytes: number
  total_bytes: number
  first_observed_at: string
  last_observed_at: string
}

export interface RealmTrafficUsageResponse {
  from: string
  to: string
  timezone: string
  enabled: boolean
  reported: boolean
  collected_at?: string
  error?: string
  items: RealmTrafficUsage[]
}

export interface NetworkInterfaceTrafficUsage {
  key: string
  name: string
  index: number
  mac?: string
  kind: string
  up: boolean
  loopback: boolean
  primary: boolean
  present: boolean
  received_bytes: number
  sent_bytes: number
  total_bytes: number
  first_observed_at: string
  last_observed_at: string
}

export interface NetworkInterfaceTrafficResponse {
  from: string
  to: string
  timezone: string
  reported: boolean
  collected_at?: string
  error?: string
  warnings?: string[]
  items: NetworkInterfaceTrafficUsage[]
}

export interface HAProxyConfig {
  enabled?: boolean
  binary_path?: string
  config_path?: string
  service_name?: string
  rules?: HAProxyRule[]
}

export interface HAProxyRule {
  customer_route?: CustomerRouteConfig
  id?: string
  name?: string
  enabled?: boolean
  listen_address?: string
  listen_port?: number
  primary?: HAProxyRealmTarget
  backups?: HAProxyRealmTarget[]
  check_interval_seconds?: number
  connect_timeout_seconds?: number
  fall?: number
  rise?: number
}

export interface HAProxyRealmTarget {
  agent_id?: string
  realm_rule_id?: string
  address?: string
  port?: number
}

export interface HAProxySnapshot {
  running?: boolean
  collected_at: string
  socket_path?: string
  error?: string
  rules?: HAProxyRuleRuntimeStatus[]
}

export interface HAProxyRuleRuntimeStatus {
  rule_id?: string
  name?: string
  listen_port?: number
  status: 'primary' | 'backup' | 'unavailable' | 'unknown' | string
  active_role?: 'primary' | 'backup' | string
  active_backup_index?: number
  active_agent_id?: string
  targets?: HAProxyTargetRuntimeStatus[]
}

export interface HAProxyTargetRuntimeStatus {
  role: 'primary' | 'backup' | string
  backup_index?: number
  agent_id?: string
  realm_rule_id?: string
  address?: string
  port?: number
  server_name?: string
  status: string
  healthy: boolean
  active: boolean
  current_sessions?: number
  total_sessions?: number
  check_status?: string
  check_description?: string
  check_duration_ms?: number
  last_change_seconds?: number
  total_downtime_seconds?: number
}

export interface AdminUser {
  id?: number
  username: string
  display_name?: string
  avatar_url?: string
  role?: 'admin' | 'operator' | 'area_manager'
  agent_ids?: string[]
  outbound_create_enabled?: boolean
  updated_at: string
}

export interface OperatorAdminView {
  id: number
  username: string
  display_name?: string
  enabled: boolean
  created_at: string
  updated_at: string
}

export interface AdminAuthResponse {
  user: AdminUser
  system?: SystemInfo
}

export interface CustomerUser {
  id: number
  username: string
  display_name?: string
  owner_type?: string
  owner_id?: number
  enabled: boolean
  created_at: string
  updated_at: string
}

export interface CustomerBilling {
  mode: 'assignment' | 'customer_total' | string
  amount?: number
  currency?: 'CNY' | 'USDT' | string
  cycle?: 'month' | 'quarter' | 'semiannual' | 'year' | string
  start_date?: string
  expire_date?: string
}

export interface CustomerAuthResponse {
  user: CustomerUser
}

export interface CustomerAssignment {
  id: number
  customer_id: number
  agent_id: string
  inbound_id: number
  inbound_tag?: string
  client_id?: string
  client_email?: string
  price_mode?: 'inherit' | 'override' | string
  revenue_amount?: number
  revenue_currency?: 'CNY' | 'USDT' | string
  revenue_cycle?: 'month' | 'quarter' | 'semiannual' | 'year' | string
  public_client_name?: string
  remark?: string
  enabled: boolean
  front_proxies?: FrontProxyNodeView[]
  created_at: string
  updated_at: string
}

export interface CustomerAssignmentSourceView {
  agent_id: string
  agent_name?: string
}

export interface AreaManagerAssignment {
  id: number
  manager_id: number
  agent_id: string
  inbound_id: number
  inbound_tag?: string
  client_email?: string
  public_client_name?: string
  enabled: boolean
  created_at: string
  updated_at: string
  node_only?: boolean
}

export interface AreaManagerOutboundGrant {
  manager_id: number
  agent_id: string
  outbound_tag: string
  created_at: string
}

export interface FrontProxyNode {
  id: number
  name: string
  protocol: string
  share_url?: string
  enabled: boolean
  remark?: string
  created_at: string
  updated_at: string
}

export interface FrontProxyNodeView {
  id: number
  name: string
  protocol: string
  enabled: boolean
}

export type CustomerAssignmentDraft = Pick<CustomerAssignment,
  'agent_id' | 'inbound_id' | 'inbound_tag' | 'client_id' | 'client_email' | 'public_client_name'
>

export interface CustomerAdminView extends CustomerUser {
  assignments: CustomerAssignment[]
  front_proxies?: FrontProxyNodeView[]
  billing?: CustomerBilling
}

export interface CustomerSubscriptionURLResponse {
  clash_subscription_url: string
  mihomo_subscription_url: string
}

export interface CustomerBillingDiagnostic {
  assignment_id: number
  customer_id: number
  customer_name?: string
  agent_id: string
  inbound_id: number
  inbound_tag?: string
  client_id?: string
  client_email?: string
  status: 'matched' | 'legacy' | 'mismatch' | 'missing' | string
  message: string
  current_client_id?: string
  current_client_email?: string
  current_client_name?: string
  can_rebind: boolean
  price_mode?: 'inherit' | 'override' | string
  revenue_amount?: number
  revenue_currency?: string
  revenue_cycle?: string
}

export interface CustomerBillingReconciliationResponse {
  items: CustomerBillingDiagnostic[]
  matched: number
  legacy: number
  mismatch: number
  missing: number
}

export interface AreaManagerAdminView {
  realm_enabled?: boolean
  line_enabled?: boolean
  landing_enabled?: boolean
  front_link_enabled?: boolean
  line_agent_ids?: string[]
  landing_agent_ids?: string[]
  id: number
  username: string
  display_name?: string
  recommendation_token?: string
  enabled: boolean
  agent_ids?: string[]
  billing_enabled?: boolean
  revenue_amount?: number
  revenue_currency?: 'CNY' | 'USDT'
  revenue_cycle?: 'month' | 'quarter' | 'semiannual' | 'year'
  outbound_create_enabled?: boolean
  outbound_grants?: AreaManagerOutboundGrant[]
  front_proxies?: FrontProxyNodeView[]
  assignments?: AreaManagerAssignment[]
  customers?: CustomerAdminView[]
  created_at: string
  updated_at: string
}

export interface CustomerLinkStep {
  role: string
  label: string
  country_code?: string
  country_name?: string
  exit_ip?: string
}

export interface CustomerLinkView {
  entrances?: CustomerLinkEntrance[]
  route_type?: CustomerRouteConfig['type']
  traffic_reported_at?: string
  assignment_id: number
  entry_client_name: string
  inbound_tag?: string
  client_email?: string
  client_remark?: string
  import_name?: string
  import_url?: string
  shadowrocket_import_url?: string
  remark?: string
  summary: string
  exit_country_code?: string
  exit_country_name?: string
  exit_type?: 'residential' | 'datacenter'
  exit_ip?: string
  resolved: boolean
  unresolved_reason?: string
  revenue_amount?: number
  revenue_currency?: 'CNY' | 'USDT' | string
  revenue_cycle?: 'month' | 'quarter' | 'semiannual' | 'year' | string
  traffic_multiplier?: number
  traffic_upload_bytes?: number
  traffic_download_bytes?: number
  traffic_used_bytes?: number
  traffic_limit_bytes?: number
  traffic_reset?: 'never' | 'hourly' | 'daily' | 'weekly' | 'monthly' | string
  traffic_reset_day?: number
  traffic_reset_supported?: boolean
  node_expire_time?: number
  xray_expire_time?: number
  start_time?: number
  expire_time?: number
  expire_cycle?: 'month' | 'quarter' | 'semiannual' | 'year' | string
  expire_auto_renew?: boolean
  steps: CustomerLinkStep[]
  updated_at: string
}

export interface CustomerLinkEntrance {
  assignment_id: number
  name: string
  route_type?: CustomerRouteConfig['type']
  status: 'online' | 'offline' | 'disabled' | 'unresolved'
  import_url?: string
  shadowrocket_import_url?: string
  ix_paths?: { role: 'forward' | 'primary' | 'backup'; names: string[] }[]
}

export interface CustomerOverviewResponse {
  billing?: CustomerBilling
  user: CustomerUser
  generated_at: string
  clash_subscription_url?: string
  mihomo_subscription_url?: string
  announcements?: CustomerAnnouncement[]
  read_announcement_ids?: string[]
  links: CustomerLinkView[]
}

export interface CustomerDailyUsage {
  date: string
  upload_bytes: number
  download_bytes: number
  total_bytes: number
  counted_bytes: number
  links?: CustomerDailyLinkUsage[]
}

export interface CustomerDailyLinkUsage {
  assignment_id: number
  upload_bytes: number
  download_bytes: number
  total_bytes: number
  counted_bytes: number
}

export interface CustomerTrafficRecord {
  recorded_at: string
  upload_bytes: number
  download_bytes: number
  total_bytes: number
}

export interface CustomerUsageResponse {
  generated_at: string
  range_start: string
  range_end: string
  upload_bytes: number
  download_bytes: number
  raw_total_bytes: number
  counted_total_bytes: number
  quota_bytes: number
  remaining_bytes: number
  unlimited: boolean
  daily: CustomerDailyUsage[]
  records?: CustomerTrafficRecord[]
}

export type SupportConversationStatus = 'open' | 'closed'
export type SupportSenderRole = 'customer' | 'admin' | 'area_manager'

export interface SupportConversation {
  id: number
  customer_id: number
  customer_username: string
  customer_display_name?: string
  owner_type: string
  owner_id: number
  is_guest?: boolean
  guest_ip?: string
  referral_area_manager_id?: number
  referral_area_manager_username?: string
  referral_area_manager_display_name?: string
  status: SupportConversationStatus
  last_message_preview?: string
  last_sender_role?: SupportSenderRole
  last_message_at?: string
  unread_count: number
  created_at: string
  updated_at: string
}

export interface SupportMessage {
  id: number
  conversation_id: number
  sender_role: SupportSenderRole
  sender_account_id: number
  sender_name: string
  body: string
  created_at: string
}

export interface SupportCustomerMessageResponse {
  message: SupportMessage
  auto_reply?: SupportMessage
}

export type SupportAutoReplyMode = 'disabled' | 'custom' | 'inherit'

export interface SupportAutoReplySettings {
  scope_type: 'global' | 'area_manager' | string
  scope_id: number
  mode: SupportAutoReplyMode | string
  sender_name?: string
  message?: string
  updated_by_role?: string
  updated_by_account_id?: number
  updated_at: string
}

export interface SupportAutoReplyConfigResponse {
  scope_type: 'global' | 'area_manager' | string
  scope_id: number
  scope_name?: string
  settings: SupportAutoReplySettings
  global: SupportAutoReplySettings
  effective: SupportAutoReplySettings
}

export interface SupportThreadResponse {
  conversation: SupportConversation
  messages: SupportMessage[]
  support_online: boolean
}

export interface SupportConversationListResponse {
  conversations: SupportConversation[]
  unread_count: number
}

export interface SupportStartConversationResponse {
  conversation: SupportConversation
  message?: SupportMessage
}

export interface SupportUnreadResponse {
  unread_count: number
}

export interface SystemInfo {
  role: string
  version: string
  build_time?: string
  git_commit?: string
  go_version?: string
  platform?: string
}

export interface UpdateAgentStatus {
  agent_id: string
  agent_name?: string
  version?: string
  os?: string
  arch?: string
  package_name?: string
  supported: boolean
  update_available: boolean
  reason?: string
}

export interface UpdateLatestInfo {
  repo: string
  package_prefix: string
  current_server_version: string
  latest_version: string
  latest_tag: string
  latest_server_version?: string
  latest_server_tag?: string
  latest_client_version?: string
  latest_client_tag?: string
  server_update_available: boolean
  client_update_available_count: number
  supported_client_count: number
  unknown_client_count: number
  unsupported_client_count: number
  assets?: string[]
  server_assets?: string[]
  client_assets?: string[]
  agent_status?: UpdateAgentStatus[]
  fetched_at: string
}

export interface UpdateResponse {
  status: string
  count?: number
  skipped?: number
  failed?: number
  batch_id?: string
  logs?: ClientUpdateLog[]
  latest?: UpdateLatestInfo
  agent_status?: UpdateAgentStatus[]
}

export interface ClientUpdateLog {
  id: number
  batch_id: string
  agent_id: string
  agent_name: string
  version: string
  target_version: string
  os: string
  arch: string
  decision: string
  force?: boolean
  reason_code: string
  reason: string
  action_id?: number
  created_at: string
  task_status?: string
  task_error?: string
  claimed_at?: string
  completed_at?: string
  confirmed_at?: string
}


export interface ExchangeRatesResponse {
  base: string
  date: string
  rates: Record<string, number>
  source?: string
  fetched_at?: string
  stale?: boolean
  error?: string
}

export interface ClientInstallInfo {
  server_url: string
  registration_token: string
  install_script_url: string
  poll_interval: string
  request_timeout_seconds: number
  server_skip_tls_verify: boolean
  realm_auto_install: boolean
  realm_version?: string
  realm_download_base_url?: string
  haproxy_auto_install?: boolean
  xui_auto_install?: boolean
}

export interface TagSettingsResponse {
  tags: string[]
}

export interface AgentTagInventoryItem {
  tag: string
  agent_count: number
  protected?: boolean
}

export interface AreaAgentTagsResponse {
  agent_id: string
  tags: string[]
}

export interface FrontendSettings {
  announcements?: CustomerAnnouncement[]
  announcement_history?: CustomerAnnouncementHistory[]
}

export type CustomerAnnouncementLevel = 'info' | 'success' | 'warning' | 'error'

export interface CustomerAnnouncement {
  id: string
  enabled: boolean
  level?: CustomerAnnouncementLevel
  title: string
  content?: string
  link_label?: string
  link_url?: string
  starts_at?: string
  ends_at?: string
}

export interface CustomerAnnouncementHistory extends CustomerAnnouncement {
  id: string
  announcement_id: string
  action: string
  recorded_at: string
}

export interface ScheduledTaskSettings {
  alert_sweep: ScheduledTaskConfig
  daily_traffic_report: ScheduledTaskConfig
}

export interface ScheduledTaskConfig {
  enabled: boolean
  time_of_day?: string
  interval_minutes?: number
  interval_days?: number
}

export interface TelegramBot {
  id: number
  name: string
  chat_id: string
  enabled: boolean
  has_bot_token: boolean
  notify_expiry: boolean
  notify_support: boolean
  created_at: string
  updated_at: string
}

export interface XUIRouteTrace {
  match_scope: string
  rule_index?: number
  outbound_tag?: string
  balancer_tag?: string
  has_global_rules?: boolean
  global_rule_indexes?: number[]
  note?: string
}

export interface XUINodeView {
  export_endpoint?: EntryEndpoint
  ix_export_endpoint?: EntryEndpoint
  id: number
  tag?: string
  remark?: string
  protocol?: string
  listen?: string
  port?: number
  network?: string
  security?: string
  tls_server_name?: string
  alpn?: string
  ws_path?: string
  ws_host?: string
  grpc_service?: string
  reality_public_key?: string
  reality_short_id?: string
  reality_fingerprint?: string
  reality_spider_x?: string
  enabled: boolean
  expiry_time?: number
  up?: number
  down?: number
  total?: number
  all_time?: number
  client_count?: number
  online_count?: number
  can_assign_all_clients?: boolean
  route: XUIRouteTrace
  realm_target_agent_id?: string
  realm_target_agent_name?: string
  realm_target_inbound_id?: number
  realm_target_inbound_tag?: string
}

export interface XUIClientView {
  export_endpoint?: EntryEndpoint
  ix_export_endpoint?: EntryEndpoint
  config_enabled?: boolean
  client_id?: string
  inbound_id: number
  inbound_tag?: string
  inbound_remark?: string
  protocol?: string
  email?: string
  comment?: string
  enabled: boolean
  auth_uuid?: string
  auth_password?: string
  flow?: string
  import_url?: string
  shadowrocket_import_url?: string
  limit_ip?: number
  total_gb?: number
  traffic_reset?: 'never' | 'hourly' | 'daily' | 'weekly' | 'monthly' | string
  traffic_reset_day?: number
  traffic_reset_supported?: boolean
  expiry_time?: number
  sub_id?: string
  created_at?: number
  updated_at?: number
  up?: number
  down?: number
  all_time?: number
  traffic_total?: number
  last_online?: number
  route: XUIRouteTrace
  forward_type?: 'realm' | 'haproxy' | string
  is_realm_forwarded?: boolean
  realm_listen_port?: number
  realm_listen_tag?: string
  realm_source_agent_id?: string
  realm_target_agent_id?: string
  realm_target_inbound_id?: number
  realm_target_inbound_tag?: string
  realm_target_agent_name?: string
}

export interface XUIOutboundView {
  fingerprint?: string
  delete_blocked_reason?: string
  tag?: string
  protocol?: string
  target?: string
  address?: string
  port?: number
  send_through?: string
  network?: string
  security?: string
  tls_server_name?: string
  ws_path?: string
  ws_host?: string
  up?: number
  down?: number
  total?: number
  is_default?: boolean
}

export interface OutboundLinkLibraryItem {
  id?: string
  name: string
  protocol: string
  tag: string
  outbound: Record<string, unknown>
  created_at?: string
  updated_at?: string
}

export interface XUIBalancerView {
  tag?: string
  selectors?: string[]
  strategy?: string
  fallback_tag?: string
  outbound_tags?: string[]
}

export interface XUIRoutingRuleView {
  raw_rule?: Record<string, unknown>
  validity?: 'valid' | 'partial' | 'invalid' | 'disabled'
  validity_reasons?: string[]
  index: number
  fingerprint?: string
  protected?: boolean
  enabled?: boolean
  type?: string
  inbound_tags?: string[]
  users?: string[]
  outbound_tag?: string
  balancer_tag?: string
  domain?: string[]
  ip?: string[]
  port?: string[]
  source_port?: string[]
  source_ip?: string[]
  network?: string[]
  protocol?: string[]
  vless_route?: string[]
  summary?: string
}

export interface XUILocalCertificate {
  id: string
  name?: string
  subject?: string
  issuer?: string
  dns_names?: string[]
  cert_path?: string
  key_path?: string
  source_dir?: string
  not_after?: string
}

export interface XUIOverview {
  agent_id: string
  agent_name?: string
  base_url?: string
  reported_at: string
  collected_at: string
  summary: VPSSummary
  node_count: number
  client_count: number
  online_client_count: number
  nodes: XUINodeView[]
  clients: XUIClientView[]
  outbounds: XUIOutboundView[]
  outbounds_fingerprint?: string
  balancers?: XUIBalancerView[]
  routing_rules: XUIRoutingRuleView[]
  routing_rules_fingerprint?: string
  editable_routing_rules?: XUIRoutingRuleView[]
  certificates: XUILocalCertificate[]
  client_config_saves?: XUIClientConfigSave[]
}

export interface XUIAction {
  id: number
  agent_id: string
  kind: string
  status: string
  payload?: Record<string, unknown>
  result?: Record<string, unknown>
  error?: string
  created_at: string
  updated_at: string
  claimed_at?: string
  completed_at?: string
}

export interface XUIClientConfigChanges {
  enabled?: boolean
  total_bytes?: number
  expiry_time?: number
  traffic_reset?: string
  traffic_reset_day?: number
}

export interface XUIClientConfigRequest {
  request_id: string
  client_id?: string
  inbound_id: number
  inbound_tag?: string
  email: string
  billing: XUIClientBillingConfig
  previous_billing: XUIClientBillingConfig | null
  changes: XUIClientConfigChanges
  expected: XUIClientConfigChanges
}

export interface XUIClientConfigSave {
  request_id: string
  client_id?: string
  inbound_id: number
  inbound_tag?: string
  email: string
  billing: XUIClientBillingConfig
  billing_saved: boolean
  action?: XUIAction
}

export interface DashboardTotals {
  agent_count: number
  tagged_agent_count: number
  node_count: number
  client_count: number
  online_client_count: number
  outbound_count: number
  routing_rule_count: number
  link_count: number
  chain_count: number
}

export interface DashboardTagView {
  tag: string
  agent_count: number
  node_count: number
  client_count: number
  online_client_count: number
}

export interface DashboardAgentView extends AgentListItem {
  assignment_roles?: { line: boolean; landing: boolean }
  route_paths?: AgentRoutePathSummary[]
  node_count: number
  client_count: number
  online_client_count: number
  outbound_count: number
  routing_rule_count: number
}

export interface AgentRealtimeMetrics {
  agent_id: string
  agent_name?: string
  client_version?: string
  client_os?: string
  client_arch?: string
  system_version?: string
  reported_at?: string
  summary: VPSSummary
  haproxy?: HAProxySnapshot
}

export interface DashboardRealtimeMessage {
  type: 'snapshot' | 'metrics'
  metrics?: AgentRealtimeMetrics[]
  metric?: AgentRealtimeMetrics
}

export interface AgentRefreshResponse {
  status: string
  mode: 'websocket'
  message?: string
}

export interface TopologyInboundRef {
  agent_id: string
  agent_name?: string
  agent_tags?: string[]
  inbound_id: number
  inbound_tag?: string
  inbound_name?: string
  protocol?: string
  port?: number
  network?: string
  security?: string
  ws_path?: string
  ws_host?: string
  domains?: string[]
  ips?: string[]
  resolved_ips?: string[]
  entry_addresses?: string[]
  entry_ips?: string[]
  entry_mappings?: TopologyEntryMapping[]
}

export interface TopologyEntryMapping {
  address?: string
  external_port?: number
  internal_port?: number
  protocol?: string
  note?: string
  resolved_ips?: string[]
}

export interface TopologyOutboundRef {
  agent_id: string
  agent_name?: string
  agent_tags?: string[]
  outbound_tag?: string
  protocol?: string
  target?: string
  address?: string
  port?: number
  listen_port?: number
  network?: string
  security?: string
  tls_server_name?: string
  ws_path?: string
  ws_host?: string
  resolved_ips?: string[]
  target_ip?: string
  target_geo?: IPGeoView
}

export interface TopologyLinkView {
  key: string
  source: TopologyOutboundRef
  target: TopologyInboundRef
  final_target?: TopologyInboundRef
  realm_hops?: TopologyInboundRef[]
  match_score: number
  match_confidence?: string
  match_reason?: string
  match_explanation?: string
  match_fields?: string[]
  loop_detected?: boolean
  unresolved_reason?: string
}

export interface ClientChainStep {
  step_type: string
  agent_id: string
  agent_name?: string
  agent_tags?: string[]
  label: string
  detail?: string
  protocol?: string
  port?: number
  route_scope?: string
  rule_index?: number
  outbound_tag?: string
  target?: string
  target_ip?: string
  target_geo?: IPGeoView
  match_reason?: string
}

export interface IPGeoView {
  ip?: string
  country_code?: string
  country_name?: string
  region_name?: string
  city?: string
}

export interface ClientChainView {
  key: string
  root_agent_id: string
  root_agent_name?: string
  root_agent_tags?: string[]
  root_client_email?: string
  root_client_remark?: string
  root_client_enabled: boolean
  root_inbound_id?: number
  root_inbound_tag?: string
  root_inbound_enabled?: boolean
  matched_link_count: number
  loop_detected?: boolean
  unresolved_reason?: string
  steps: ClientChainStep[]
}

export interface GlobalDashboardView {
  generated_at: string
  totals: DashboardTotals
  tags: DashboardTagView[]
  agents: DashboardAgentView[]
  links: TopologyLinkView[]
  client_chains: ClientChainView[]
}
