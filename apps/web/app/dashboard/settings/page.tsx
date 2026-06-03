"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Copy, Trash2 } from "lucide-react";
import { auditApi, workspaceApi, type AuditLog } from "@/lib/api";
import { useSession } from "@/lib/session";
import { Badge, Button, Card, CardContent, CardHeader, CardTitle, Input, Spinner } from "@/components/ui";

export default function SettingsPage() {
  const { activeWorkspace, user } = useSession();
  const ws = activeWorkspace?.id;
  const qc = useQueryClient();

  const endpoint = useQuery({
    queryKey: ["endpoint", ws],
    queryFn: () => workspaceApi.endpoint(ws!),
    enabled: !!ws,
  });
  const toggleEndpoint = useMutation({
    mutationFn: (enabled: boolean) => workspaceApi.setEndpointEnabled(ws!, enabled),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["endpoint", ws] }),
  });
  const activity = useQuery({
    queryKey: ["audit-logs", ws],
    queryFn: () => auditApi.list(ws!),
    enabled: !!ws,
  });

  if (!ws) return <p className="text-sm text-[var(--color-muted-fg)]">Select a workspace first.</p>;

  return (
    <div className="space-y-6">
      <h1 className="text-2xl font-bold tracking-tight">Settings</h1>

      <Card>
        <CardHeader><CardTitle>Workspace</CardTitle></CardHeader>
        <CardContent className="space-y-2 text-sm">
          <Row label="Name" value={activeWorkspace?.name ?? ""} />
          <Row label="Slug" value={activeWorkspace?.slug ?? ""} mono />
        </CardContent>
      </Card>

      <Card>
        <CardHeader><CardTitle>MCP endpoint</CardTitle></CardHeader>
        <CardContent>
          {endpoint.isLoading ? <Spinner /> : (
            <div className="space-y-3">
              <div className="flex items-center gap-2">
                <code className="flex-1 truncate rounded-[var(--radius)] border bg-[var(--color-muted)] px-3 py-2 text-sm">
                  {endpoint.data?.url}
                </code>
                <Button variant="outline" size="icon" aria-label="Copy"
                  onClick={() => endpoint.data && navigator.clipboard.writeText(endpoint.data.url)}>
                  <Copy className="h-4 w-4" />
                </Button>
              </div>
              <div className="flex items-center justify-between">
                <Badge tone={endpoint.data?.endpoint.enabled ? "success" : "danger"}>
                  {endpoint.data?.endpoint.enabled ? "Enabled" : "Disabled"}
                </Badge>
                <Button
                  variant="outline"
                  size="sm"
                  disabled={toggleEndpoint.isPending}
                  onClick={() => toggleEndpoint.mutate(!endpoint.data?.endpoint.enabled)}
                >
                  {toggleEndpoint.isPending ? (
                    <Spinner />
                  ) : endpoint.data?.endpoint.enabled ? (
                    "Disable endpoint"
                  ) : (
                    "Enable endpoint"
                  )}
                </Button>
              </div>
              <p className="text-xs text-[var(--color-muted-fg)]">
                Disabling stops the endpoint from serving any agent requests (HTTP 403) without
                deleting your tools.
              </p>
            </div>
          )}
        </CardContent>
      </Card>

      <EndpointKeys wsID={ws} />

      <Card>
        <CardHeader><CardTitle>Account</CardTitle></CardHeader>
        <CardContent className="space-y-2 text-sm">
          <Row label="Name" value={user?.name ?? ""} />
          <Row label="Email" value={user?.email ?? ""} />
        </CardContent>
      </Card>

      <Card>
        <CardHeader><CardTitle>Activity</CardTitle></CardHeader>
        <CardContent>
          {activity.isLoading ? (
            <Spinner />
          ) : activity.data?.audit_logs.length ? (
            <ul className="divide-y text-sm">
              {activity.data.audit_logs.map((e) => (
                <li key={e.id} className="flex items-center justify-between gap-3 py-2.5">
                  <span className="flex items-center gap-2">
                    <Badge tone="primary">{actionLabel(e.action)}</Badge>
                    <span className="truncate text-[var(--color-muted-fg)]">{e.target}</span>
                  </span>
                  <time className="shrink-0 text-xs text-[var(--color-muted-fg)]">
                    {new Date(e.created_at).toLocaleString()}
                  </time>
                </li>
              ))}
            </ul>
          ) : (
            <p className="text-sm text-[var(--color-muted-fg)]">No activity yet.</p>
          )}
        </CardContent>
      </Card>
    </div>
  );
}

// actionLabel turns "integration.spec_imported" into "Spec imported".
function actionLabel(action: AuditLog["action"]): string {
  const last = action.split(".").pop() ?? action;
  const words = last.replace(/_/g, " ");
  return words.charAt(0).toUpperCase() + words.slice(1);
}

function EndpointKeys({ wsID }: { wsID: string }) {
  const qc = useQueryClient();
  const [name, setName] = useState("");
  const [freshToken, setFreshToken] = useState<string | null>(null);

  const keys = useQuery({
    queryKey: ["endpoint-keys", wsID],
    queryFn: () => workspaceApi.listKeys(wsID),
  });
  const create = useMutation({
    mutationFn: (n: string) => workspaceApi.createKey(wsID, n),
    onSuccess: (res) => {
      setFreshToken(res.token);
      setName("");
      qc.invalidateQueries({ queryKey: ["endpoint-keys", wsID] });
    },
  });
  const revoke = useMutation({
    mutationFn: (id: string) => workspaceApi.revokeKey(wsID, id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["endpoint-keys", wsID] }),
  });

  const active = keys.data?.keys.filter((k) => !k.revoked_at) ?? [];

  return (
    <Card>
      <CardHeader><CardTitle>Access keys</CardTitle></CardHeader>
      <CardContent className="space-y-4">
        <p className="text-sm text-[var(--color-muted-fg)]">
          {active.length === 0
            ? "No keys — the MCP endpoint is open. Create a key to require authentication."
            : "Agents must send one of these keys as a Bearer token to reach the MCP endpoint."}
        </p>

        {freshToken && (
          <div className="space-y-2 rounded-[var(--radius)] border border-[var(--color-success)] bg-[var(--color-success)]/10 p-3">
            <p className="text-xs font-medium">Copy this key now — it won't be shown again.</p>
            <div className="flex items-center gap-2">
              <code className="flex-1 truncate rounded bg-[var(--color-muted)] px-2 py-1 text-sm">{freshToken}</code>
              <Button variant="outline" size="icon" aria-label="Copy key"
                onClick={() => navigator.clipboard.writeText(freshToken)}>
                <Copy className="h-4 w-4" />
              </Button>
              <Button variant="ghost" size="sm" onClick={() => setFreshToken(null)}>Done</Button>
            </div>
          </div>
        )}

        <form
          className="flex gap-2"
          onSubmit={(e) => { e.preventDefault(); create.mutate(name.trim() || "default"); }}
        >
          <Input placeholder="Key name (e.g. claude-desktop)" value={name} onChange={(e) => setName(e.target.value)} />
          <Button type="submit" disabled={create.isPending}>
            {create.isPending ? <Spinner /> : "Create key"}
          </Button>
        </form>

        {keys.isLoading ? (
          <Spinner />
        ) : keys.data?.keys.length ? (
          <ul className="divide-y text-sm">
            {keys.data.keys.map((k) => (
              <li key={k.id} className="flex items-center justify-between gap-3 py-2.5">
                <span className="min-w-0">
                  <code className="font-medium">{k.prefix}…</code>{" "}
                  <span className="text-[var(--color-muted-fg)]">{k.name}</span>
                  <span className="block text-xs text-[var(--color-muted-fg)]">
                    {k.last_used_at ? `last used ${new Date(k.last_used_at).toLocaleString()}` : "never used"}
                  </span>
                </span>
                {k.revoked_at ? (
                  <Badge tone="danger">revoked</Badge>
                ) : (
                  <Button variant="ghost" size="icon" aria-label="Revoke key"
                    disabled={revoke.isPending}
                    onClick={() => { if (confirm(`Revoke key ${k.prefix}…? Agents using it will lose access.`)) revoke.mutate(k.id); }}>
                    <Trash2 className="h-4 w-4 text-[var(--color-danger)]" />
                  </Button>
                )}
              </li>
            ))}
          </ul>
        ) : null}
      </CardContent>
    </Card>
  );
}

function Row({ label, value, mono }: { label: string; value: string; mono?: boolean }) {
  return (
    <div className="flex items-center justify-between border-b py-2 last:border-0">
      <span className="text-[var(--color-muted-fg)]">{label}</span>
      <span className={mono ? "font-mono" : ""}>{value}</span>
    </div>
  );
}
