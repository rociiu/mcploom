"use client";

import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import Link from "next/link";
import { Copy, ExternalLink } from "lucide-react";
import { analyticsApi, workspaceApi, toolApi, integrationApi } from "@/lib/api";
import { useSession } from "@/lib/session";
import { Badge, Button, Card, CardContent, CardHeader, CardTitle, Spinner } from "@/components/ui";

export default function OverviewPage() {
  const { activeWorkspace } = useSession();
  const ws = activeWorkspace?.id;

  // Analytics can be scoped to one integration; "" means all.
  const [integrationId, setIntegrationId] = useState("");
  const filter = integrationId || undefined;

  const integrations = useQuery({
    queryKey: ["integrations", ws, "all"],
    queryFn: () => integrationApi.list(ws!, { limit: 200 }),
    enabled: !!ws,
  });
  const endpoint = useQuery({
    queryKey: ["endpoint", ws],
    queryFn: () => workspaceApi.endpoint(ws!),
    enabled: !!ws,
  });
  const summary = useQuery({
    queryKey: ["summary", ws, integrationId],
    queryFn: () => analyticsApi.summary(ws!, filter),
    enabled: !!ws,
  });
  const tools = useQuery({
    queryKey: ["tools", ws],
    queryFn: () => toolApi.list(ws!),
    enabled: !!ws,
  });
  const top = useQuery({
    queryKey: ["top-tools", ws, integrationId],
    queryFn: () => analyticsApi.topTools(ws!, filter),
    enabled: !!ws,
  });
  const timeseries = useQuery({
    queryKey: ["analytics-timeseries", ws, integrationId],
    queryFn: () => analyticsApi.timeseries(ws!, filter),
    enabled: !!ws,
  });

  if (!ws) return <EmptyWorkspace />;

  const s = summary.data?.summary;
  const allTools = tools.data?.tools ?? [];
  const scopedTools = integrationId ? allTools.filter((t) => t.integration_id === integrationId) : allTools;
  const enabledCount = scopedTools.filter((t) => t.enabled).length;

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight">Overview</h1>
          <p className="text-sm text-[var(--color-muted-fg)]">{activeWorkspace?.name}</p>
        </div>
        <label className="flex items-center gap-2 text-sm">
          <span className="text-[var(--color-muted-fg)]">Integration</span>
          <select
            className="h-9 rounded-[var(--radius)] border bg-transparent px-2.5 text-sm focus:outline-none focus:ring-2 focus:ring-[var(--color-primary)]"
            value={integrationId}
            onChange={(e) => setIntegrationId(e.target.value)}
          >
            <option value="">All integrations</option>
            {integrations.data?.integrations.map((i) => (
              <option key={i.id} value={i.id}>{i.name}</option>
            ))}
          </select>
        </label>
      </div>

      <Card>
        <CardHeader><CardTitle>Your MCP endpoint</CardTitle></CardHeader>
        <CardContent>
          {endpoint.isLoading ? (
            <Spinner />
          ) : (
            <div className="flex items-center gap-2">
              <code className="flex-1 truncate rounded-[var(--radius)] border bg-[var(--color-muted)] px-3 py-2 text-sm">
                {endpoint.data?.url}
              </code>
              <Button
                variant="outline"
                size="icon"
                aria-label="Copy"
                onClick={() => endpoint.data && navigator.clipboard.writeText(endpoint.data.url)}
              >
                <Copy className="h-4 w-4" />
              </Button>
            </div>
          )}
          <p className="mt-2 text-xs text-[var(--color-muted-fg)]">
            Point Claude, Cursor, or any MCP client at this URL.
          </p>
        </CardContent>
      </Card>

      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <Stat label="Requests (30d)" value={s ? String(s.total_requests) : "—"} />
        <Stat label="Success rate" value={s ? `${Math.round(s.success_rate * 100)}%` : "—"} />
        <Stat label="Avg latency" value={s ? `${Math.round(s.avg_latency_ms)} ms` : "—"} />
        <Stat label="Enabled tools" value={String(enabledCount)} />
      </div>

      <Card>
        <CardHeader><CardTitle>Requests over time</CardTitle></CardHeader>
        <CardContent>
          {timeseries.isLoading ? (
            <Spinner />
          ) : timeseries.data?.timeseries?.length ? (
            <RequestsChart points={timeseries.data.timeseries} />
          ) : (
            <p className="text-sm text-[var(--color-muted-fg)]">No request history yet.</p>
          )}
        </CardContent>
      </Card>

      <Card>
        <CardHeader><CardTitle>Most used tools</CardTitle></CardHeader>
        <CardContent>
          {top.data?.top_tools?.length ? (
            <ul className="divide-y">
              {top.data.top_tools.map((t) => (
                <li key={t.tool_name} className="flex items-center justify-between py-2.5 text-sm">
                  <code>{t.tool_name}</code>
                  <span className="flex items-center gap-3 text-[var(--color-muted-fg)]">
                    <span>{t.requests} calls</span>
                    <Badge tone={t.success_rate > 0.95 ? "success" : "danger"}>
                      {Math.round(t.success_rate * 100)}%
                    </Badge>
                  </span>
                </li>
              ))}
            </ul>
          ) : (
            <p className="text-sm text-[var(--color-muted-fg)]">
              No invocations yet. Try a tool in the{" "}
              <Link href="/dashboard/playground" className="text-[var(--color-primary)] hover:underline">Playground</Link>.
            </p>
          )}
        </CardContent>
      </Card>

      <div className="flex gap-3">
        <Link href="/dashboard/integrations/new"><Button>New integration</Button></Link>
        <a href="https://github.com/mcploom/mcploom/blob/main/docs/mcp-usage.md" target="_blank" rel="noreferrer">
          <Button variant="outline">MCP usage docs <ExternalLink className="h-4 w-4" /></Button>
        </a>
      </div>
    </div>
  );
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <Card>
      <CardContent className="pt-6">
        <p className="text-sm text-[var(--color-muted-fg)]">{label}</p>
        <p className="mt-1 text-2xl font-bold">{value}</p>
      </CardContent>
    </Card>
  );
}

function RequestsChart({
  points,
}: {
  points: { day: string; requests: number; errors: number }[];
}) {
  const width = 640;
  const height = 180;
  const pad = 24;
  const max = Math.max(1, ...points.map((p) => Math.max(p.requests, p.errors)));
  const step = (width - pad * 2) / Math.max(1, points.length);
  const barWidth = Math.max(4, Math.min(18, step * 0.56));
  const fmt = new Intl.DateTimeFormat(undefined, { month: "short", day: "numeric" });

  return (
    <div className="space-y-3">
      <div className="h-48 w-full overflow-hidden rounded-[var(--radius)] border bg-[var(--color-muted)]/35 p-3">
        <svg viewBox={`0 0 ${width} ${height}`} role="img" aria-label="Daily request volume" className="h-full w-full">
          <line x1={pad} y1={height - pad} x2={width - pad} y2={height - pad} stroke="currentColor" className="text-[var(--color-border)]" />
          {points.map((p, i) => {
            const x = pad + i * step + (step - barWidth) / 2;
            const requestHeight = ((height - pad * 2) * p.requests) / max;
            const errorHeight = ((height - pad * 2) * p.errors) / max;
            const y = height - pad - requestHeight;
            const errorY = height - pad - errorHeight;
            return (
              <g key={p.day}>
                <rect x={x} y={y} width={barWidth} height={requestHeight} rx="2" className="fill-[var(--color-primary)]" />
                {p.errors > 0 && (
                  <rect x={x + barWidth * 0.18} y={errorY} width={barWidth * 0.64} height={errorHeight} rx="2" className="fill-[var(--color-danger)]" />
                )}
              </g>
            );
          })}
        </svg>
      </div>
      <div className="flex items-center justify-between gap-3 text-xs text-[var(--color-muted-fg)]">
        <span>{fmt.format(new Date(points[0].day))}</span>
        <span className="flex items-center gap-4">
          <span className="inline-flex items-center gap-1.5"><span className="h-2 w-2 rounded-sm bg-[var(--color-primary)]" />Requests</span>
          <span className="inline-flex items-center gap-1.5"><span className="h-2 w-2 rounded-sm bg-[var(--color-danger)]" />Errors</span>
        </span>
        <span>{fmt.format(new Date(points[points.length - 1].day))}</span>
      </div>
    </div>
  );
}

function EmptyWorkspace() {
  return (
    <div className="grid min-h-[60vh] place-items-center text-center">
      <div>
        <h2 className="text-lg font-semibold">Create a workspace to get started</h2>
        <p className="mt-1 text-sm text-[var(--color-muted-fg)]">Use the switcher in the sidebar.</p>
      </div>
    </div>
  );
}
