"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { Copy, ExternalLink } from "lucide-react";
import { analyticsApi, workspaceApi, toolApi } from "@/lib/api";
import { useSession } from "@/lib/session";
import { Badge, Button, Card, CardContent, CardHeader, CardTitle, Spinner } from "@/components/ui";

export default function OverviewPage() {
  const { activeWorkspace } = useSession();
  const ws = activeWorkspace?.id;

  const endpoint = useQuery({
    queryKey: ["endpoint", ws],
    queryFn: () => workspaceApi.endpoint(ws!),
    enabled: !!ws,
  });
  const summary = useQuery({
    queryKey: ["summary", ws],
    queryFn: () => analyticsApi.summary(ws!),
    enabled: !!ws,
  });
  const tools = useQuery({
    queryKey: ["tools", ws],
    queryFn: () => toolApi.list(ws!),
    enabled: !!ws,
  });
  const top = useQuery({
    queryKey: ["top-tools", ws],
    queryFn: () => analyticsApi.topTools(ws!),
    enabled: !!ws,
  });

  if (!ws) return <EmptyWorkspace />;

  const s = summary.data?.summary;
  const enabledCount = tools.data?.tools.filter((t) => t.enabled).length ?? 0;

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold tracking-tight">Overview</h1>
        <p className="text-sm text-[var(--color-muted-fg)]">{activeWorkspace?.name}</p>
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
        <CardHeader><CardTitle>Most used tools</CardTitle></CardHeader>
        <CardContent>
          {top.data?.top_tools.length ? (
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
        <a href="https://github.com/conduithq/conduit/blob/main/docs/mcp-usage.md" target="_blank" rel="noreferrer">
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
