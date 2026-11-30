// Typed client for the webgam API, grouped by resource.
import { request } from '@/lib/http';
import type {
  APIToken,
  AuditEntry,
  DashboardResponse,
  GamInfo,
  IssuedToken,
  Job,
  JobInput,
  ProjectInput,
  ProjectView,
  Run,
  SessionView,
  SettingsValues,
  VerifyResult,
} from '@/types';

export { ApiError, codeOf, messageOf, setUnauthorizedHandler } from '@/lib/http';

export const auth = {
  session: () => request<SessionView>({ url: '/auth/session' }),
  login: (payload: { login: string; password: string; captcha?: string }) =>
    request<{ authenticated: boolean }>({ url: '/auth/login', method: 'POST', data: payload }),
  logout: () => request<void>({ url: '/auth/logout', method: 'POST' }),
  /** keycloakHref is a browser navigation, not a JSON call. */
  keycloakHref: '/api/auth/keycloak',
};

export const dashboard = {
  load: () => request<DashboardResponse>({ url: '/dashboard' }),
};

export const projects = {
  list: () => request<{ projects: ProjectView[] }>({ url: '/projects' }),
  get: (slug: string) => request<ProjectView>({ url: `/projects/${encodeURIComponent(slug)}` }),
  create: (payload: ProjectInput) =>
    request<ProjectView>({ url: '/projects', method: 'POST', data: payload }),
  update: (slug: string, payload: ProjectInput) =>
    request<ProjectView>({ url: `/projects/${encodeURIComponent(slug)}`, method: 'PUT', data: payload }),
  remove: (slug: string) =>
    request<void>({ url: `/projects/${encodeURIComponent(slug)}`, method: 'DELETE' }),
  verify: (slug: string) =>
    request<VerifyResult>({ url: `/projects/${encodeURIComponent(slug)}/verify`, method: 'POST' }),
  importSections: () => request<{ projects: ProjectView[] }>({ url: '/projects/import', method: 'POST' }),
  uploadCredentials: (slug: string, kind: string, file: File) => {
    const form = new FormData();
    form.append('kind', kind);
    form.append('file', file);
    return request<ProjectView>({
      url: `/projects/${encodeURIComponent(slug)}/credentials`,
      method: 'POST',
      data: form,
    });
  },
};

export const runs = {
  list: (params: { project?: string; status?: string; limit?: number; offset?: number } = {}) =>
    request<{ runs: Run[]; total: number; limit: number; offset: number }>({ url: '/runs', params }),
  get: (id: number) => request<Run>({ url: `/runs/${id}` }),
  start: (payload: { project: string; command?: string; argv?: string[]; interactive?: boolean }) =>
    request<Run>({ url: '/runs', method: 'POST', data: payload }),
  cancel: (id: number) => request<void>({ url: `/runs/${id}/cancel`, method: 'POST' }),
  input: (id: number, line: string) =>
    request<void>({ url: `/runs/${id}/input`, method: 'POST', data: { line } }),
  streamHref: (id: number) => `/api/runs/${id}/stream`,
};

export const jobs = {
  list: (project?: string) =>
    request<{ jobs: Job[] }>({ url: '/jobs', params: project ? { project } : undefined }),
  listByProject: (slug: string) =>
    request<{ jobs: Job[] }>({ url: `/projects/${encodeURIComponent(slug)}/jobs` }),
  get: (id: number) => request<Job>({ url: `/jobs/${id}` }),
  create: (slug: string, payload: JobInput) =>
    request<Job>({ url: `/projects/${encodeURIComponent(slug)}/jobs`, method: 'POST', data: payload }),
  update: (id: number, payload: JobInput) =>
    request<Job>({ url: `/jobs/${id}`, method: 'PUT', data: payload }),
  remove: (id: number) => request<void>({ url: `/jobs/${id}`, method: 'DELETE' }),
  runNow: (id: number) => request<Run>({ url: `/jobs/${id}/run`, method: 'POST' }),
};

export const gam = {
  info: () => request<GamInfo>({ url: '/gam' }),
  update: (version: string) => request<unknown>({ url: '/gam/update', method: 'POST', data: { version } }),
  activate: (version: string) => request<void>({ url: '/gam/activate', method: 'POST', data: { version } }),
};

export interface SettingsLimits {
  max_concurrent_runs: number;
  max_output_kb: number;
  allow_raw_commands: boolean;
  update_check: boolean;
  retention_days_max: number;
  locales: string[];
  themes: string[];
}

export const settings = {
  get: () => request<{ values: SettingsValues; limits: SettingsLimits }>({ url: '/settings' }),
  update: (values: SettingsValues) =>
    request<SettingsValues>({ url: '/settings', method: 'PUT', data: values }),
};

export const tokens = {
  list: () => request<{ tokens: APIToken[] }>({ url: '/tokens' }),
  create: (name: string) => request<IssuedToken>({ url: '/tokens', method: 'POST', data: { name } }),
  revoke: (id: number) => request<void>({ url: `/tokens/${id}`, method: 'DELETE' }),
};

export const audit = {
  list: (
    params: { project?: string; action?: string; operator?: string; limit?: number; offset?: number } = {},
  ) => request<{ entries: AuditEntry[]; total: number; limit: number; offset: number }>({ url: '/audit', params }),
};

export const system = {
  health: () =>
    request<{ status: string; database: string; gam?: string; uptime_s: number }>({ url: '/health' }),
  version: () => request<{ version: string; commit: string; go: string; started: string }>({ url: '/version' }),
};
