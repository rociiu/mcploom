"use client";

import { useQuery } from "@tanstack/react-query";
import { Copy } from "lucide-react";
import { workspaceApi } from "@/lib/api";
import { useSession } from "@/lib/session";
import { Badge, Button, Card, CardContent, CardHeader, CardTitle, Spinner } from "@/components/ui";

export default function SettingsPage() {
  const { activeWorkspace, user } = useSession();
  const ws = activeWorkspace?.id;

  const endpoint = useQuery({
    queryKey: ["endpoint", ws],
    queryFn: () => workspaceApi.endpoint(ws!),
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
              <Badge tone={endpoint.data?.endpoint.enabled ? "success" : "danger"}>
                {endpoint.data?.endpoint.enabled ? "Enabled" : "Disabled"}
              </Badge>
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
    </div>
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
