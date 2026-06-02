"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { Plug } from "lucide-react";
import { integrationApi } from "@/lib/api";
import { useSession } from "@/lib/session";
import { Badge, Button, Card, CardContent, Spinner } from "@/components/ui";

export default function IntegrationsPage() {
  const { activeWorkspace } = useSession();
  const ws = activeWorkspace?.id;
  const { data, isLoading } = useQuery({
    queryKey: ["integrations", ws],
    queryFn: () => integrationApi.list(ws!),
    enabled: !!ws,
  });

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight">Integrations</h1>
          <p className="text-sm text-[var(--color-muted-fg)]">Connect a REST API and generate MCP tools.</p>
        </div>
        <Link href="/dashboard/integrations/new"><Button>New integration</Button></Link>
      </div>

      {isLoading ? (
        <Spinner />
      ) : data?.integrations.length ? (
        <div className="space-y-3">
          {data.integrations.map((i) => (
            <Card key={i.id}>
              <CardContent className="flex items-center justify-between py-4">
                <div>
                  <p className="font-medium">{i.name}</p>
                  <p className="text-sm text-[var(--color-muted-fg)]">{i.base_url || "no base URL"}</p>
                </div>
                <Badge tone="primary">{i.source_type}</Badge>
              </CardContent>
            </Card>
          ))}
        </div>
      ) : (
        <Card>
          <CardContent className="flex flex-col items-center gap-3 py-16 text-center">
            <Plug className="h-8 w-8 text-[var(--color-muted-fg)]" />
            <p className="font-medium">No integrations yet</p>
            <p className="max-w-sm text-sm text-[var(--color-muted-fg)]">
              Import an OpenAPI spec to automatically generate MCP tools.
            </p>
            <Link href="/dashboard/integrations/new"><Button>Create your first</Button></Link>
          </CardContent>
        </Card>
      )}
    </div>
  );
}
