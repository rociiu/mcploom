"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Copy } from "lucide-react";
import { auditApi, workspaceApi, type AuditLog } from "@/lib/api";
import { useSession } from "@/lib/session";
import { Badge, Button, Card, CardContent, CardHeader, CardTitle, Spinner } from "@/components/ui";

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

function Row({ label, value, mono }: { label: string; value: string; mono?: boolean }) {
  return (
    <div className="flex items-center justify-between border-b py-2 last:border-0">
      <span className="text-[var(--color-muted-fg)]">{label}</span>
      <span className={mono ? "font-mono" : ""}>{value}</span>
    </div>
  );
}
