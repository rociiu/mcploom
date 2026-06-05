// Typed client for the MCPLoom API. All dashboard data access goes through here
// so auth, base URL, and error handling live in one place.

export const API_URL =
  process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080";

const TOKEN_KEY = "mcploom_token";

export function getToken(): string | null {
  if (typeof window === "undefined") return null;
  return window.localStorage.getItem(TOKEN_KEY);
}

export function setToken(token: string | null) {
  if (typeof window === "undefined") return;
  if (token) window.localStorage.setItem(TOKEN_KEY, token);
  else window.localStorage.removeItem(TOKEN_KEY);
}

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

async function request<T>(
  method: string,
  path: string,
  body?: unknown,
): Promise<T> {
  const headers: Record<string, string> = {};
  const token = getToken();
  if (token) headers["Authorization"] = `Bearer ${token}`;
  let payload: BodyInit | undefined;
  if (body !== undefined) {
    headers["Content-Type"] = "application/json";
    payload = JSON.stringify(body);
  }

  const res = await fetch(`${API_URL}${path}`, { method, headers, body: payload });
  const text = await res.text();
  let data: unknown = {};
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      data = { error: text };
    }
  }
  if (!res.ok) {
    // A 401 on a request we authenticated means the session expired: clear it
    // and bounce to login (preserving the return path). 401s without a token —
    // e.g. a failed login attempt — fall through to the thrown error instead.
    if (res.status === 401 && token) {
      handleSessionExpired();
    }
    const message =
      typeof data === "object" && data !== null && "error" in data && typeof data.error === "string"
        ? data.error
        : res.statusText;
    throw new ApiError(res.status, message);
  }
  return data as T;
}

function handleSessionExpired() {
  setToken(null);
  if (typeof window === "undefined") return;
  const path = window.location.pathname;
  if (path.startsWith("/login") || path.startsWith("/register")) return;
  const next = path + window.location.search;
  window.location.href = `/login?next=${encodeURIComponent(next)}`;
}

export const api = {
  get: <T>(p: string) => request<T>("GET", p),
  post: <T>(p: string, b?: unknown) => request<T>("POST", p, b),
  put: <T>(p: string, b?: unknown) => request<T>("PUT", p, b),
  patch: <T>(p: string, b?: unknown) => request<T>("PATCH", p, b),
  del: <T>(p: string) => request<T>("DELETE", p),
};

// --- Domain types (mirror internal/domain) ---

export interface User { id: string; email: string; name: string; }
export interface Workspace { id: string; name: string; slug: string; }
export interface Integration {
  id: string; workspace_id: string; name: string;
  source_type: string; base_url: string; created_at: string;
  spec_url?: string; spec_synced_at?: string;
}

export interface SpecDiff {
  added: string[];
  removed: string[];
  changed: { name: string; changes: string[] }[];
  unchanged: number;
}
export type ParamLocation = "path" | "query" | "header" | "body";
export interface ResponseShape {
  max_tokens?: number;
  timeout_ms?: number;
  jsonpath?: string;
  strip_fields?: string[];
}
export interface RetryConfig {
  max_attempts?: number;
  on_status_codes?: number[];
  initial_delay_ms?: number;
}
export interface Tool {
  id: string; integration_id: string; name: string; description: string; enabled: boolean;
  method: string; path_template: string;
  input_schema: unknown; output_schema?: unknown;
  param_locations: Record<string, ParamLocation>;
  tags?: string[]; tool_set?: string; response_shape?: ResponseShape; retry?: RetryConfig;
}
export interface RunResult {
  status_code: number;
  headers: Record<string, string>;
  body?: unknown;
  raw_body?: string;
  latency_ms: number;
  request: { method: string; url: string; headers: Record<string, string>; body?: string };
}
export interface AnalyticsSummary {
  total_requests: number; success_rate: number; avg_latency_ms: number; error_count: number;
}
export interface ToolUsage { tool_name: string; requests: number; success_rate: number; }
export type Role = "owner" | "admin" | "member";
export interface Member {
  user_id: string;
  email: string;
  name: string;
  role: Role;
  joined_at: string;
}
export interface Invitation {
  id: string;
  email: string;
  role: Role;
  created_at: string;
  expires_at: string;
}
export interface EndpointKey {
  id: string;
  name: string;
  prefix: string;
  created_at: string;
  last_used_at?: string;
  revoked_at?: string;
}
export interface AuditLog {
  id: string;
  action: string;
  target: string;
  actor_id?: string;
  metadata?: Record<string, unknown>;
  created_at: string;
}

// --- Endpoints ---

export const authApi = {
  register: (b: { email: string; name: string; password: string }) =>
    api.post<{ token: string; user: User }>("/api/v1/auth/register", b),
  login: (b: { email: string; password: string }) =>
    api.post<{ token: string; user: User }>("/api/v1/auth/login", b),
  me: () => api.get<{ user: User; workspaces: Workspace[] }>("/api/v1/me"),
};

export const workspaceApi = {
  list: () => api.get<{ workspaces: Workspace[] }>("/api/v1/workspaces"),
  create: (name: string) =>
    api.post<{ workspace: Workspace }>("/api/v1/workspaces", { name }),
  endpoint: (ws: string) =>
    api.get<{ url: string; endpoint: { enabled: boolean; public_id: string } }>(
      `/api/v1/workspaces/${ws}/endpoint`,
    ),
  setEndpointEnabled: (ws: string, enabled: boolean) =>
    api.patch<{ endpoint: { enabled: boolean; public_id: string } }>(
      `/api/v1/workspaces/${ws}/endpoint`,
      { enabled },
    ),
  listKeys: (ws: string) =>
    api.get<{ keys: EndpointKey[] }>(`/api/v1/workspaces/${ws}/endpoint/keys`),
  createKey: (ws: string, name: string) =>
    api.post<{ key: EndpointKey; token: string }>(
      `/api/v1/workspaces/${ws}/endpoint/keys`,
      { name },
    ),
  revokeKey: (ws: string, keyID: string) =>
    api.del<void>(`/api/v1/workspaces/${ws}/endpoint/keys/${keyID}`),
  remove: (ws: string) => api.del<void>(`/api/v1/workspaces/${ws}`),
};

export const teamApi = {
  members: (ws: string) =>
    api.get<{ members: Member[] }>(`/api/v1/workspaces/${ws}/members`),
  updateRole: (ws: string, userID: string, role: Role) =>
    api.patch<{ role: Role }>(`/api/v1/workspaces/${ws}/members/${userID}`, { role }),
  removeMember: (ws: string, userID: string) =>
    api.del<void>(`/api/v1/workspaces/${ws}/members/${userID}`),
  invitations: (ws: string) =>
    api.get<{ invitations: Invitation[] }>(`/api/v1/workspaces/${ws}/invitations`),
  invite: (ws: string, email: string, role: Role) =>
    api.post<{ invitation: Invitation; token: string; accept_url: string }>(
      `/api/v1/workspaces/${ws}/invitations`,
      { email, role },
    ),
  revokeInvitation: (ws: string, id: string) =>
    api.del<void>(`/api/v1/workspaces/${ws}/invitations/${id}`),
  accept: (token: string) =>
    api.post<{ workspace: Workspace }>("/api/v1/invitations/accept", { token }),
};

const w = (ws: string) => `/api/v1/workspaces/${ws}`;
const pageQuery = (page?: { limit?: number; offset?: number; q?: string }) => {
  if (!page) return "";
  const params = new URLSearchParams();
  if (page.limit !== undefined) params.set("limit", String(page.limit));
  if (page.offset !== undefined) params.set("offset", String(page.offset));
  if (page.q) params.set("q", page.q);
  const q = params.toString();
  return q ? `?${q}` : "";
};

export const integrationApi = {
  list: (ws: string, page?: { limit?: number; offset?: number }) =>
    api.get<{ integrations: Integration[] }>(`${w(ws)}/integrations${pageQuery(page)}`),
  create: (ws: string, b: { name: string; base_url?: string; source_type?: string }) =>
    api.post<{ integration: Integration }>(`${w(ws)}/integrations`, b),
  get: (ws: string, id: string) =>
    api.get<{ integration: Integration; auth_type: string }>(`${w(ws)}/integrations/${id}`),
  update: (ws: string, id: string, b: { name: string; base_url?: string }) =>
    api.patch<{ integration: Integration }>(`${w(ws)}/integrations/${id}`, b),
  import: (ws: string, id: string, b: { spec?: string; url?: string }) =>
    api.post<{ title: string; base_url: string; tools_generated: number; tool_names: string[] }>(
      `${w(ws)}/integrations/${id}/import`, b),
  configureAuth: (ws: string, id: string, b: { type: string; config: unknown }) =>
    api.put<{ type: string; status: string }>(`${w(ws)}/integrations/${id}/auth`, b),
  remove: (ws: string, id: string) => api.del<void>(`${w(ws)}/integrations/${id}`),
  // Spec lifecycle: preview drift, then re-sync (preserving tool curation).
  specDiff: (ws: string, id: string, b?: { spec?: string; url?: string }) =>
    api.post<{ diff: SpecDiff; has_changes: boolean; source_url: string }>(
      `${w(ws)}/integrations/${id}/spec/diff`, b ?? {}),
  specResync: (ws: string, id: string, b?: { spec?: string; url?: string }) =>
    api.post<{ diff: SpecDiff }>(`${w(ws)}/integrations/${id}/spec/resync`, b ?? {}),
  // OAuth2 authorization-code (per-user) account connection.
  oauthAuthorize: (ws: string, id: string, redirectTo?: string) =>
    api.post<{ authorization_url: string }>(`${w(ws)}/integrations/${id}/oauth/authorize`, {
      redirect_to: redirectTo,
    }),
  oauthStatus: (ws: string, id: string) =>
    api.get<{ connected: boolean }>(`${w(ws)}/integrations/${id}/oauth/status`),
  oauthDisconnect: (ws: string, id: string) =>
    api.del<void>(`${w(ws)}/integrations/${id}/oauth/token`),
};

export const toolApi = {
  list: (ws: string, page?: { limit?: number; offset?: number; q?: string }) =>
    api.get<{ tools: Tool[] }>(`${w(ws)}/tools${pageQuery(page)}`),
  get: (ws: string, id: string) => api.get<{ tool: Tool }>(`${w(ws)}/tools/${id}`),
  update: (ws: string, id: string, b: Partial<Pick<Tool, "name" | "description" | "enabled" | "tags" | "tool_set" | "response_shape" | "retry">>) =>
    api.patch<{ tool: Tool }>(`${w(ws)}/tools/${id}`, b),
  run: (ws: string, id: string, args: Record<string, unknown>) =>
    api.post<{ result: RunResult }>(`${w(ws)}/tools/${id}/run`, { arguments: args }),
  remove: (ws: string, id: string) => api.del<void>(`${w(ws)}/tools/${id}`),
};

/** iq builds an `?integration_id=` query suffix for analytics filtering. */
const iq = (integrationId?: string) => (integrationId ? `?integration_id=${integrationId}` : "");

export const analyticsApi = {
  summary: (ws: string, integrationId?: string) =>
    api.get<{ summary: AnalyticsSummary }>(`${w(ws)}/analytics/summary${iq(integrationId)}`),
  topTools: (ws: string, integrationId?: string) =>
    api.get<{ top_tools: ToolUsage[] }>(`${w(ws)}/analytics/top-tools${iq(integrationId)}`),
  timeseries: (ws: string, integrationId?: string) =>
    api.get<{ timeseries: { day: string; requests: number; errors: number }[] }>(
      `${w(ws)}/analytics/timeseries${iq(integrationId)}`),
};

export const auditApi = {
  list: (ws: string, page: { limit?: number; offset?: number } = { limit: 50 }) =>
    api.get<{ audit_logs: AuditLog[] }>(`${w(ws)}/audit-logs${pageQuery(page)}`),
};
