// API payload types: mirrors of the Go views in internal/models and
// internal/handlers. Keep the field names identical to the JSON tags.
export type AuthMode = 'none' | 'account' | 'keycloak';
export type ThemePreference = 'light' | 'dark' | 'system';
export type RunStatus = 'queued' | 'running' | 'succeeded' | 'failed' | 'canceled' | 'timeout';
export type RunSource = 'console' | 'job' | 'setup' | 'system';
export type ProjectAuthMode = 'oauth2' | 'service_account';
export type AuthState = 'none' | 'pending' | 'ready' | 'error';

export interface Identity {
  authenticated: boolean;
  kind: string;
  name: string;
  email: string;
}

export interface BuildInfo {
  version: string;
  commit: string;
  go: string;
}

export interface SettingsValues {
  default_locale: string;
  default_theme: string;
  run_timeout_minutes: number;
  interactive_timeout_minutes: number;
  max_concurrent_runs: number;
  max_output_kb: number;
  retention_days: number;
  allow_raw_commands: boolean;
  update_check_enabled: boolean;
}

export interface SessionView {
  mode: AuthMode;
  authenticated: boolean;
  open: boolean;
  operator?: Identity;
  captcha: { enabled: boolean; site_key?: string };
  keycloak: { enabled: boolean };
  defaults: SettingsValues;
  version: BuildInfo;
  gam_version: string;
  locales: string[];
  themes: string[];
}

export interface Project {
  id: number;
  slug: string;
  name: string;
  domain: string;
  customer_id: string;
  admin_email: string;
  auth_mode: ProjectAuthMode;
  auth_state: AuthState;
  config_dir: string;
  drive_dir: string;
  enabled: boolean;
  last_verified_at?: string;
  last_verify_status: string;
  created_by: string;
  created_at: string;
  updated_at: string;
}

export interface ProjectView extends Project {
  section_exists: boolean;
  has_client_secrets: boolean;
  has_service_account: boolean;
  has_token: boolean;
}

export interface ProjectInput {
  slug?: string;
  name: string;
  domain?: string;
  customer_id?: string;
  admin_email?: string;
  auth_mode?: ProjectAuthMode;
  enabled?: boolean;
}

export interface VerifyResult {
  ok: boolean;
  status: string;
  output: string;
  version: string;
  section: string;
  verified_at: string;
}

export interface Run {
  id: number;
  project_id: number;
  project_slug: string;
  job_id?: number;
  source: RunSource;
  argv: string[];
  status: RunStatus;
  interactive: boolean;
  exit_code?: number;
  started_at?: string;
  finished_at?: string;
  duration_ms: number;
  output?: string;
  output_bytes: number;
  truncated: boolean;
  operator: string;
  client_ip: string;
  error?: string;
  created_at: string;
}

export interface Job {
  id: number;
  project_id: number;
  project_slug: string;
  name: string;
  command: string;
  argv: string[];
  interval_minutes: number;
  timeout_minutes: number;
  enabled: boolean;
  last_run_at?: string;
  next_run_at?: string;
  last_status: string;
  last_run_id?: number;
  last_error: string;
  created_by: string;
  created_at: string;
  updated_at: string;
}

export interface JobInput {
  name: string;
  command: string;
  interval_minutes: number;
  timeout_minutes: number;
  enabled?: boolean;
}

export interface GamAsset {
  name: string;
  url: string;
  size: number;
  sha256: string;
  arch: string;
  glibc: string;
  legacy: boolean;
}

export interface GamRelease {
  version: string;
  tag: string;
  published_at: string;
  url: string;
  assets: GamAsset[];
}

export interface GamInstall {
  version: string;
  path: string;
  sha256: string;
  asset: string;
  source: string;
  active: boolean;
  verified: boolean;
  installed_at: string;
}

export interface GamInfo {
  binary: string;
  version: string;
  active_version: string;
  arch: string;
  glibc: string;
  installs: GamInstall[];
  latest?: GamRelease;
  update_available: boolean;
  update_check_enabled: boolean;
  updating: boolean;
  progress?: { version: string; downloaded: number; total: number; started_at: string };
  error?: string;
}

export interface AuditEntry {
  id: number;
  at: string;
  operator: string;
  client_ip: string;
  action: string;
  project_slug: string;
  target: string;
  detail: string;
}

export interface APIToken {
  id: number;
  name: string;
  prefix: string;
  created_by: string;
  created_at: string;
  last_used_at?: string;
  revoked_at?: string;
}

export interface IssuedToken {
  token: string;
  id: number;
  name: string;
  prefix: string;
  created_by: string;
  created_at: string;
}

export interface Stats {
  projects: number;
  runs_24h: number;
  failures_24h: number;
  active_runs: number;
  jobs: number;
  next_job_at?: string;
  last_run?: Run;
}

export interface DashboardResponse {
  stats: Stats;
  gam_version: string;
  version: string;
}

export interface StreamEvent {
  seq: number;
  type: 'snapshot' | 'chunk' | 'state' | 'end';
  stream?: 'stdout' | 'stderr';
  text?: string;
  run?: Run;
  at: string;
}
