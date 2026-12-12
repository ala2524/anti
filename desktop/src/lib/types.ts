export interface PortableConfig {
  portable?: boolean;
  data_dir?: string;
}

export interface PortableFileInfo {
  name: string;
  path: string;
  exists: boolean;
  size: number;
  modified?: string;
  is_dir?: boolean;
}

export interface DeviceVerificationStatus {
  agy_installed: boolean;
  agy_path?: string;
  cli_authenticated: boolean;
  cred_store_present: boolean;
  device_state_present: boolean;
  machine_marker: boolean;
  verified: boolean;
  needs_verification: boolean;
  reason?: string;
  detail?: string;
}

export interface InfoResponse {
  gui_version: string;
  gui_commit: string;
  gui_build_date: string;
  cli_version: string;
  anti_path: string;
  anti_found: boolean;
  anti_error?: string;
  portable: boolean;
  portable_root: string;
  data_dir: string;
  config_path: string;
  config: PortableConfig;
  files: PortableFileInfo[];
  path_installed: boolean;
  path_target_dir?: string;
  path_supported: boolean;
  tray_active?: boolean;
  device_verification?: DeviceVerificationStatus;
}

export interface CommandSpec {
  name: string;
  description: string;
  category: string;
  needs_args: boolean;
  dangerous: boolean;
  long_running: boolean;
}

export interface ArgSpec {
  name: string;
  required: boolean;
  raw: string;
}

export interface FlagSpec {
  name: string;
  shorthand?: string;
  type: string;
  default?: string;
  description: string;
  options?: string[];
  global?: boolean;
}

export interface CommandsResponse {
  commands: CommandSpec[];
  root_flags?: FlagSpec[];
  updated_at: string;
}

export interface CommandDetail {
  name: string;
  description: string;
  usage: string;
  aliases?: string[];
  args?: ArgSpec[];
  flags?: FlagSpec[];
  subcommands?: CommandSpec[];
  needs_args: boolean;
  dangerous: boolean;
  long_running: boolean;
  raw_help: string;
}

export interface ModelQuotaDetail {
  provider: string;
  name: string;
  remaining_pct: number;
  used_pct: number;
  reset_time?: string;
}

export interface QuotaBucket {
  id: string;
  name: string;
  description?: string;
  window: "weekly" | "5h" | string;
  remaining_fraction: number;
  remaining_pct: number;
  used_pct: number;
  reset_time?: string;
}

export interface QuotaGroup {
  name: string;
  description?: string;
  buckets: QuotaBucket[];
}

export type AccountTier = "ultra" | "pro" | "student" | "plus" | "free" | "";
export type AccountAuthState =
  | "logged_in"
  | "pending_login"
  | "validation_required"
  | "reauth_required"
  | "blocked"
  | "paid_disabled";

export type AccountHealthStatus =
  | "healthy"
  | "validation_required"
  | "blocked"
  | "paid_disabled"
  | "reauth_required"
  | "cooldown"
  | "exhausted"
  | "pending";

export interface AccountSummary {
  id?: string;
  email: string;
  name?: string;
  tier?: AccountTier;
  logged_in?: boolean;
  auth_state?: AccountAuthState;
  health_status?: AccountHealthStatus;
  status_reason?: string;
  validation_url?: string;
  cooldown_until?: string;
  status?: string;
  active_cli?: boolean;
  active_ide?: boolean;
  token_expired?: boolean;
  token_expiry?: string;
  gem_pro?: string;
  gem_flash?: string;
  claude?: string;
  gem_pro_pct?: number | null;
  gem_flash_pct?: number | null;
  claude_pct?: number | null;
  avg_remaining_pct?: number | null;
  avg_used_pct?: number | null;
  five_hour_remaining_pct?: number | null;
  five_hour_used_pct?: number | null;
  weekly_remaining_pct?: number | null;
  weekly_used_pct?: number | null;
  gemini_usable_pct?: number | null;
  claude_usable_pct?: number | null;
  efficiency_score?: number;
  five_hour_reset_time?: string;
  weekly_reset_time?: string;
  gemini_weekly_reset_time?: string;
  claude_weekly_reset_time?: string;
  weekly_started?: boolean;
  has_live_usage?: boolean;
  usage_groups?: QuotaGroup[];
  quota_updated_at?: string;
  models?: ModelQuotaDetail[];
}

export interface DoctorCheck {
  key: string;
  status: "ok" | "warn" | "error";
  detail: string;
}

export interface DoctorResponse {
  checks: DoctorCheck[];
  raw: string;
  ok: boolean;
  error?: string;
}

export interface AccountsResponse {
  accounts: AccountSummary[];
  raw?: string;
  error?: string;
  cached?: boolean;
  live_synced_at?: string;
}

export interface RunRequest {
  command: string;
  args?: string[];
  flags?: Record<string, unknown>;
  confirm?: boolean;
}

export interface RunResponse {
  job_id: string;
  command_line: string;
}

export interface JobEvent {
  job_id?: string;
  kind: "output" | "clear" | "done";
  text?: string;
  exit_code?: number;
  error?: string;
}

export interface ConfigUpdateRequest {
  portable?: boolean;
  data_dir?: string;
  create_marker?: boolean;
}

export interface ConfigUpdateResponse {
  saved?: boolean;
  portable: boolean;
  portable_root: string;
  data_dir: string;
  config_path: string;
  config: PortableConfig;
  files: PortableFileInfo[];
}

export interface PathActionResponse {
  installed: boolean;
  changed: boolean;
  path_target_dir: string;
  message: string;
}

export type OpenFolderTarget = "data" | "portable";

export interface OpenFolderResponse {
  opened: string;
}

export interface BrowserProfileInfo {
  browser_id: string;
  browser_name: string;
  profile_dir: string;
  display_name: string;
  email?: string;
}

export interface BrowserInfo {
  id: string;
  name: string;
  executable_path: string;
  supports_profile: boolean;
  is_default?: boolean;
  profiles: BrowserProfileInfo[];
}

export interface BrowsersResponse {
  browsers: BrowserInfo[];
}

export interface StopJobResponse {
  stopped: boolean;
}

export interface ShutdownResponse {
  status: string;
}

export interface AppStatusResponse {
  running: boolean;
  process_count: number;
  exe_path: string;
  available: boolean;
  message?: string;
}

export type AppControlAction = "start" | "stop" | "restart";

export interface SetAccountTierResponse {
  ok: boolean;
  email: string;
  tier: AccountTier;
}

export interface RegisterAccountEntry {
  email: string;
  tier?: AccountTier;
  name?: string;
}

export interface RegisterAccountsResponse {
  added: number;
  total: number;
  errors?: string[];
}

export type AccountSortMode =
  | "recommended"
  | "smart_gemini"
  | "smart_claude"
  | "tier"
  | "weekly"
  | "five_hour"
  | "weekly_reset"
  | "expiry";

export type TopWorkspaceMode = "antigravity" | "gateway";
export type GatewayTabId = "connections" | "keys" | "usage";
export type GatewayRoutingMode = "sticky_drain" | "pinned" | "quota_aware" | "round_robin" | "fallback";

export interface GatewayComboStep {
  provider_id: string;
  model: string;
  connection_id?: string;
  role?: "plan" | "code" | "debug" | "fast" | "" | string;
}

export interface GatewayModelPricing {
  input_per_million: number;
  cached_input_per_million?: number;
  output_per_million: number;
  is_subscription?: boolean;
}

export interface GatewayComboRecord {
  id: string;
  name: string;
  description?: string;
  strategy: string;
  steps: GatewayComboStep[];
  enabled: boolean;
  created_at: number;
  updated_at: number;
}

export interface ProviderPreset {
  id: string;
  adapter: string;
  display_name: string;
  default_base_url: string;
  auth_kind: "oauth_pkce" | "api_key" | "none" | string;
  supports_workspaces: boolean;
  supports_live_quota: boolean;
  default_models?: string[];
  description?: string;
  risk_note?: string;
}

export interface WorkspaceInfo {
  id: string;
  name?: string;
  custom_name?: boolean;
  hidden?: boolean;
  role?: string;
  plan_type?: string;
  structure?: string;
  is_default?: boolean;
  enabled?: boolean;
  cooldown_until?: number;
  cooldown_reason?: string;
  quota?: {
    models?: Record<string, { percentage: number; resetTime?: string }>;
    usage_groups?: QuotaGroup[];
    updated_at?: string;
  };
}

export interface GatewayConnection {
  id: string;
  provider_id: string;
  adapter: string;
  label: string;
  email?: string;
  base_url?: string;
  workspace_id?: string;
  workspace_name?: string;
  workspaces?: WorkspaceInfo[];
  plan_type?: string;
  auth_type: string;
  has_auth: boolean;
  quota?: {
    models?: Record<string, { percentage: number; resetTime?: string }>;
    usage_groups?: QuotaGroup[];
    updated_at?: string;
  };
  models?: string[];
  status: string;
  status_reason?: string;
  priority: number;
  enabled: boolean;
  cooldown_until: number;
  last_refresh_at: number;
  last_used_at: number;
  created_at: number;
}

export interface GatewayKeyRecord {
  id: string;
  name: string;
  key_prefix: string;
  routing_mode: GatewayRoutingMode;
  allowed_providers?: string[];
  allowed_connections?: string[];
  pinned_connection_id?: string;
  pinned_workspace_id?: string;
  allowed_models?: string[];
  rpm_limit: number;
  daily_req_limit: number;
  min_quota_pct: number;
  enabled: boolean;
  expires_at: number;
  created_at: number;
  last_used_at: number;
}

export interface GatewayProxyStatus {
  running: boolean;
  host: string;
  port: number;
  base_url: string;
  started_at?: string;
}

export interface GatewayProxyStatusResponse {
  status: GatewayProxyStatus;
  autostart: boolean;
  quota_shield_pct?: number;
  antigravity_auto_switch?: boolean;
}

export interface GatewayACPSession {
  id: string;
  model: string;
  created_at: string;
  last_used_at: string;
  turn_count: number;
  in_flight: boolean;
}

export interface GatewaySessionsResponse {
  sessions: GatewayACPSession[];
  fast_lane_hits: number;
}

export interface GatewayUsageBucket {
  id: string;
  provider_id?: string;
  model?: string;
  total_requests: number;
  success_requests: number;
  error_requests: number;
  rate_limited_count: number;
  prompt_tokens: number;
  completion_tokens: number;
  avg_latency_ms: number;
  estimated_cost_usd?: number;
  input_price_per_m?: number;
  output_price_per_m?: number;
  is_subscription?: boolean;
}

export interface GatewayUsageTimeBucket {
  bucket_unix: number;
  requests: number;
  error_requests: number;
  prompt_tokens: number;
  completion_tokens: number;
}

export interface GatewayUsageSummary {
  since_unix: number;
  total_requests: number;
  success_requests: number;
  error_requests: number;
  rate_limited_count: number;
  prompt_tokens: number;
  completion_tokens: number;
  avg_latency_ms: number;
  estimated_cost_usd?: number;
  by_provider?: GatewayUsageBucket[];
  by_model?: GatewayUsageBucket[];
  by_key?: GatewayUsageBucket[];
  time_series?: GatewayUsageTimeBucket[];
}

export interface GatewayUsageLog {
  id: number;
  timestamp: number;
  api_key_id: string;
  connection_id: string;
  provider_id: string;
  workspace_id?: string;
  model: string;
  endpoint: string;
  status_code: number;
  prompt_tokens: number;
  completion_tokens: number;
  latency_ms: number;
  error_code?: string;
  estimated_cost_usd?: number;
}

export interface GatewayUsageResponse {
  summary: GatewayUsageSummary;
  logs: GatewayUsageLog[];
}

export interface AntigravityTimeBucket {
  bucket_unix: number;
  samples: number;
  gem_pro_rem_pct: number;
  gem_flash_rem_pct: number;
  claude_rem_pct: number;
  five_hour_rem_pct: number;
  gem_pro_used_pct: number;
  gem_flash_used_pct: number;
  claude_used_pct: number;
  five_hour_used_pct: number;
}

export interface AntigravityUsageSummary {
  since_unix: number;
  switch_count: number;
  refresh_count: number;
  warmup_count: number;
  snapshot_count: number;
  time_series?: AntigravityTimeBucket[];
}

export interface AntigravityActivityLog {
  id: number;
  timestamp: number;
  email?: string;
  action: string;
  target?: string;
  status: string;
  detail?: string;
}

export interface AntigravityUsageResponse {
  summary: AntigravityUsageSummary;
  logs: AntigravityActivityLog[];
}
