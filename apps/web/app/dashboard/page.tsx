"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { Copy, ExternalLink } from "lucide-react";
import { workspaceApi } from "@/lib/api";
import { useSession } from "@/lib/session";
import { Button, Card, CardContent, CardHeader, CardTitle, Spinner } from "@/components/ui";

export default function OverviewPage() {
  const { activeWorkspace } = useSession();
  const ws = activeWorkspace?.id;

  const endpoint = useQuery({
    queryKey: ["endpoint", ws],
    queryFn: () => workspaceApi.endpoint(ws!),
    enabled: !!ws,
  });

  if (!ws) return <EmptyWorkspace />;

  const endpointURL = endpoint.data?.url ?? "";
  const mcpClientConfig = endpointURL
    ? JSON.stringify(
        {
          mcpServers: {
            [activeWorkspace?.slug ?? "mcploom"]: {
              url: endpointURL,
              headers: {
                Authorization: "Bearer <access-key>",
              },
            },
          },
        },
        null,
        2,
      )
    : "";
  const curlExample = endpointURL
    ? [
        `curl -X POST "${endpointURL}"`,
        `  -H "Content-Type: application/json"`,
        `  -H "Accept: application/json, text/event-stream"`,
        `  -H "Authorization: Bearer <access-key>"`,
        `  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}'`,
      ].join(" \\\n")
    : "";

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold tracking-tight">Overview</h1>
          <p className="text-sm text-[var(--color-muted-fg)]">{activeWorkspace?.name}</p>
        </div>
        <div className="flex flex-wrap gap-3">
          <Link href="/dashboard/integrations/new"><Button>New integration</Button></Link>
          <Link href="/dashboard/analytics"><Button variant="outline">View analytics</Button></Link>
          <Link href="/dashboard/settings"><Button variant="outline">Manage access keys</Button></Link>
          <a href="https://github.com/mcploom/mcploom/blob/main/docs/mcp-usage.md" target="_blank" rel="noreferrer">
            <Button variant="outline">MCP usage docs <ExternalLink className="h-4 w-4" /></Button>
          </a>
        </div>
      </div>

      <Card>
        <CardHeader><CardTitle>Your MCP endpoint</CardTitle></CardHeader>
        <CardContent>
          {endpoint.isLoading ? (
            <Spinner />
          ) : (
            <div className="space-y-4">
              <div className="flex items-center gap-2">
                <code className="min-w-0 flex-1 truncate rounded-[var(--radius)] border bg-[var(--color-muted)] px-3 py-2 text-sm">
                  {endpointURL}
                </code>
                <Button
                  variant="outline"
                  size="icon"
                  aria-label="Copy endpoint URL"
                  onClick={() => navigator.clipboard.writeText(endpointURL)}
                >
                  <Copy className="h-4 w-4" />
                </Button>
              </div>

              <div className="grid gap-4 lg:grid-cols-2">
                <UsageBlock
                  title="MCP client config"
                  description="Use this with clients that support remote Streamable HTTP MCP servers. Keep the Authorization header only when access keys are enabled."
                  code={mcpClientConfig}
                />
                <UsageBlock
                  title="Smoke test"
                  description="Run this request to confirm the endpoint can list tools. Replace the token with a key from Settings."
                  code={curlExample}
                />
              </div>

              <div className="grid gap-3 text-sm sm:grid-cols-3">
                <UsageStep label="URL" value="Use the endpoint above as the MCP server URL." />
                <UsageStep label="Auth" value="Create an access key in Settings and send it as a Bearer token." />
                <UsageStep label="Tools" value="Enabled dashboard tools appear through tools/list immediately." />
              </div>
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  );
}

function UsageBlock({ title, description, code }: { title: string; description: string; code: string }) {
  return (
    <div className="min-w-0 rounded-[var(--radius)] border bg-[var(--color-muted)]/35 p-3">
      <div className="flex items-start justify-between gap-3">
        <div>
          <h3 className="text-sm font-medium">{title}</h3>
          <p className="mt-1 text-xs leading-5 text-[var(--color-muted-fg)]">{description}</p>
        </div>
        <Button
          variant="outline"
          size="icon"
          className="h-8 w-8 shrink-0 bg-[var(--color-card)]"
          aria-label={`Copy ${title}`}
          onClick={() => navigator.clipboard.writeText(code)}
        >
          <Copy className="h-4 w-4" />
        </Button>
      </div>
      <pre className="mt-3 max-h-56 overflow-x-auto rounded-[var(--radius)] border bg-[var(--color-card)] p-3 text-xs leading-5">
        <code>{code}</code>
      </pre>
    </div>
  );
}

function UsageStep({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-[var(--radius)] border px-3 py-2">
      <p className="text-xs font-medium uppercase text-[var(--color-muted-fg)]">{label}</p>
      <p className="mt-1 leading-5">{value}</p>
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
