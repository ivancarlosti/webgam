// Typed client for the console API. Every mutation carries the CSRF token that
// GET /api/session seeds in the readable `webgam_csrf` cookie.

export interface ApiErrorPayload {
  error: { code: string; message: string }
}

export class ApiError extends Error {
  readonly status: number
  readonly code: string

  constructor(status: number, code: string, message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
  }
}

export interface Identity {
  sub?: string
  username?: string
  email?: string
  name?: string
  method: string
  exp: string
}

export interface SessionView {
  mode: 'none' | 'account' | 'keycloak'
  authenticated: boolean
  user: Identity | null
  recaptcha?: { site_key: string }
  keycloak: boolean
  defaults: { theme: string; locale: string; locales: string[]; themes: string[] }
  app: { version: string; commit: string }
}

export interface Dashboard {
  projects: number
  enabled_projects: number
  running: number
  runs_24h: number
  failed_24h: number
  token_active: boolean
  active_tokens: number
  auth_mode: string
  gam_available: boolean
  gam_version: string
  database_ok: boolean
}

export interface GAMInfo {
  available: boolean
  path: string
  version: string
  checked_at: string
  error: string
  cached: boolean
}

export interface Project {
  slug: string
  name: string
  admin_email: string
  customer_id: string
  config_dir: string
  auth_mode: 'oauth2' | 'service_account' | 'unknown'
  has_client_secrets: boolean
  has_service_account: boolean
  has_oauth_token: boolean
  enabled: boolean
  managed: boolean
  missing: boolean
  unmanaged: boolean
  warnings: string[] | null
  last_seen_at: string | null
  updated_at: string
}

export type CredentialKind = 'client_secrets' | 'service_account' | 'oauth_token'

export interface CreateProjectInput {
  slug: string
  admin_email?: string
  customer_id?: string
}

export interface UpdateProjectInput {
  admin_email?: string
  customer_id?: string
  enabled?: boolean
}

export interface DeleteProjectInput {
  delete_files?: boolean
}

export type ActionParamKind = 'email' | 'user' | 'group' | 'drive' | 'calendar' | 'text'

// ActionParam is one input of a preprogrammed action. The labels come from the
// server in English: they name GAM concepts, not console chrome.
export interface ActionParam {
  name: string
  label: string
  kind: ActionParamKind
  required: boolean
  default?: string
  placeholder?: string
  help?: string
}

export interface ActionStepView {
  title: string
  delay_seconds?: number
}

// ActionView is one recipe as the server renders it for one project, with the
// reason it cannot run here when available is false.
export interface ActionView {
  id: string
  category: string
  title: string
  summary: string
  destructive: boolean
  params: ActionParam[] | null
  steps: ActionStepView[] | null
  requires_raw: boolean
  min_timeout_seconds: number
  timeout_ok: boolean
  available: boolean
  blocked_code?: string
  blocked_reason?: string
}

export interface StartActionInput {
  params?: Record<string, string>
  confirmed?: boolean
}

// DirectoryEntry is one person or group the action parameter pickers suggest.
export interface DirectoryEntry {
  email: string
  name?: string
}

// DirectoryPayload is the cached listing of one project. error is set when one
// of the two GAM listings failed: the other list is still usable, and the
// parameter falls back to plain text.
export interface DirectoryPayload {
  users: DirectoryEntry[]
  groups: DirectoryEntry[]
  fetched_at: string
  cached: boolean
  truncated: boolean
  error?: string
}

export interface VerifyResult {
  ok: boolean
  exit_code: number
  stdout: string
  stderr: string
  error: string
}

export type RunStatus = 'queued' | 'running' | 'succeeded' | 'failed' | 'canceled'

export interface RunStep {
  title?: string
  argv: string[]
  command: string
}

export interface Run {
  id: number
  project_slug: string
  command: string
  argv: string[]
  action: string
  steps: RunStep[] | null
  status: RunStatus
  exit_code: number | null
  stdout: string
  stderr: string
  truncated: boolean
  interactive: boolean
  error: string
  operator: string
  client_ip: string
  source: 'ui' | 'api'
  started_at: string | null
  finished_at: string | null
  duration_ms: number
  created_at: string
}

export interface StartRunInput {
  project: string
  command?: string
  argv?: string[]
  interactive?: boolean
}

export interface TokenView {
  id: number
  name: string
  labels: string[]
  prefix: string
  allowed_cidrs: string[] | null
  has_allowlist: boolean
  created_by: string
  created_at: string
  rotated_at: string | null
  last_used_at: string | null
  last_used_ip: string
  revoked_at: string | null
  active: boolean
}

export interface TokenList {
  items: TokenView[]
  total: number
}

// Every field is optional: the server derives the name from the prefix and
// treats a missing allow-list as "any address".
export interface CreateTokenInput {
  name?: string
  labels?: string[]
  allowed_cidrs?: string[]
}

export type UpdateTokenInput = CreateTokenInput

export interface TokenSecret {
  token: TokenView
  secret: string
}

export interface SettingsValues {
  default_theme: string
  default_locale: string
  gam_timeout_seconds: number
  gam_max_concurrent_runs: number
  gam_max_output_bytes: number
  retention_days: number
  allow_raw_commands: boolean
}

export interface SettingsPayload {
  values: SettingsValues
  defaults: SettingsValues
  locales?: string[]
  themes?: string[]
}

export interface AuditEntry {
  id: number
  at: string
  operator: string
  client_ip: string
  action: string
  project: string
  target: string
  detail: string
}

export interface Paged<T> {
  items: T[]
  total: number
  limit?: number
  offset?: number
}

const CSRF_COOKIE = 'webgam_csrf'
const CSRF_HEADER = 'X-CSRF-Token'

function readCookie(name: string): string {
  for (const part of document.cookie.split(';')) {
    const [key, ...rest] = part.split('=')
    if (key.trim() === name) {
      return decodeURIComponent(rest.join('=').trim())
    }
  }
  return ''
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = { Accept: 'application/json' }
  const init: RequestInit = { method, credentials: 'same-origin', headers }
  if (body !== undefined) {
    headers['Content-Type'] = 'application/json'
    init.body = JSON.stringify(body)
  }
  if (method !== 'GET' && method !== 'HEAD') {
    const token = readCookie(CSRF_COOKIE)
    if (token) {
      headers[CSRF_HEADER] = token
    }
  }
  let response: Response
  try {
    response = await fetch(path, init)
  } catch (error) {
    throw new ApiError(0, 'network_error', error instanceof Error ? error.message : 'network error')
  }
  if (response.status === 204) {
    return undefined as T
  }
  const text = await response.text()
  const payload: unknown = text ? JSON.parse(text) : null
  if (!response.ok) {
    const envelope = payload as ApiErrorPayload | null
    throw new ApiError(
      response.status,
      envelope?.error?.code ?? 'http_error',
      envelope?.error?.message ?? response.statusText,
    )
  }
  return payload as T
}

function query(params: Record<string, string | number | undefined>): string {
  const search = new URLSearchParams()
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined && value !== '') {
      search.set(key, String(value))
    }
  }
  const suffix = search.toString()
  return suffix ? `?${suffix}` : ''
}

export const api = {
  session: () => request<SessionView>('GET', '/api/session'),
  login: (login: string, password: string, captcha: string) =>
    request<SessionView>('POST', '/api/session', { login, password, captcha }),
  logout: () => request<void>('DELETE', '/api/session'),

  stats: () => request<Dashboard>('GET', '/api/stats'),
  gam: (refresh = false) => request<GAMInfo>('GET', `/api/gam${refresh ? '?refresh=1' : ''}`),
  gamRefresh: () => request<GAMInfo>('POST', '/api/gam/refresh'),

  projects: () => request<Paged<Project>>('GET', '/api/projects'),
  project: (slug: string) => request<Project>('GET', `/api/projects/${encodeURIComponent(slug)}`),
  createProject: (input: CreateProjectInput) => request<Project>('POST', '/api/projects', input),
  updateProject: (slug: string, input: UpdateProjectInput) =>
    request<Project>('PATCH', `/api/projects/${encodeURIComponent(slug)}`, input),
  deleteProject: (slug: string, input: DeleteProjectInput = {}) =>
    request<void>('DELETE', `/api/projects/${encodeURIComponent(slug)}`, input),
  actions: (slug: string) =>
    request<Paged<ActionView>>('GET', `/api/projects/${encodeURIComponent(slug)}/actions`),
  directory: (slug: string, refresh = false) =>
    request<DirectoryPayload>(
      'GET',
      `/api/projects/${encodeURIComponent(slug)}/directory${refresh ? '?refresh=1' : ''}`,
    ),
  runAction: (slug: string, action: string, input: StartActionInput = {}) =>
    request<Run>(
      'POST',
      `/api/projects/${encodeURIComponent(slug)}/actions/${encodeURIComponent(action)}`,
      input,
    ),
  verifyProject: (slug: string) =>
    request<VerifyResult>('POST', `/api/projects/${encodeURIComponent(slug)}/verify`),
  uploadCredential: (slug: string, kind: CredentialKind, content: string) =>
    request<Project>('PUT', `/api/projects/${encodeURIComponent(slug)}/credentials/${kind}`, {
      content,
    }),
  deleteCredential: (slug: string, kind: CredentialKind) =>
    request<Project>('DELETE', `/api/projects/${encodeURIComponent(slug)}/credentials/${kind}`),

  runs: (params: { project?: string; status?: string; limit?: number; offset?: number } = {}) =>
    request<Paged<Run>>('GET', `/api/runs${query(params)}`),
  run: (id: number) => request<Run>('GET', `/api/runs/${id}`),
  startRun: (input: StartRunInput) => request<Run>('POST', '/api/runs', input),
  cancelRun: (id: number) => request<Run>('POST', `/api/runs/${id}/cancel`),
  writeRun: (id: number, data: string) => request<Run>('POST', `/api/runs/${id}/input`, { data }),

  settings: () => request<SettingsPayload>('GET', '/api/settings'),
  saveSettings: (values: SettingsValues) => request<SettingsPayload>('PUT', '/api/settings', values),

  token: () => request<TokenList>('GET', '/api/tokens'),
  createToken: (input: CreateTokenInput = {}) => request<TokenSecret>('POST', '/api/tokens', input),
  updateToken: (id: number, input: UpdateTokenInput) =>
    request<TokenView>('PATCH', `/api/tokens/${id}`, input),
  rotateToken: (id: number) => request<TokenSecret>('POST', `/api/tokens/${id}/rotate`),
  revokeToken: (id: number) => request<void>('DELETE', `/api/tokens/${id}`),

  audit: (params: { action?: string; project?: string; limit?: number; offset?: number } = {}) =>
    request<Paged<AuditEntry>>('GET', `/api/audit${query(params)}`),
}

// RunEvent mirrors services.RunEvent. The stream emits snapshot/stdout/stderr/
// meta/status/end frames, each named after its type, and stops after `end`.
// `meta` carries the transcript lines the server writes itself: the command of
// each step and the values it captured.
export interface RunEvent {
  sequence: number
  type: 'snapshot' | 'stdout' | 'stderr' | 'meta' | 'status' | 'end'
  stream?: string
  data?: string
  status?: RunStatus
  exit_code?: number | null
  error?: string
  truncated?: boolean
  at: string
}

export interface StreamHandlers {
  onEvent: (event: RunEvent) => void
  onError?: () => void
}

const streamEvents: RunEvent['type'][] = ['snapshot', 'stdout', 'stderr', 'meta', 'status', 'end']

// streamRun subscribes to the server-sent events of one run and returns the
// function that closes the connection. Frames older than `since` are dropped so
// an automatic reconnect never duplicates output.
export function streamRun(id: number, since: number, handlers: StreamHandlers): () => void {
  const source = new EventSource(`/api/runs/${id}/stream?since=${since}`)
  let lastSeen = since
  const forward = (message: MessageEvent<string>) => {
    let event: RunEvent
    try {
      event = JSON.parse(message.data) as RunEvent
    } catch {
      return
    }
    if (event.sequence <= lastSeen) {
      return
    }
    lastSeen = event.sequence
    handlers.onEvent(event)
  }
  for (const name of streamEvents) {
    source.addEventListener(name, forward as EventListener)
  }
  source.onerror = () => handlers.onError?.()
  return () => source.close()
}

// errorMessage turns anything thrown by the client into a readable string.
export function errorMessage(error: unknown): string {
  if (error instanceof Error) {
    return error.message
  }
  return String(error)
}

