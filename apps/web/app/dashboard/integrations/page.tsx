"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { Plug, Trash2 } from "lucide-react";
import { integrationApi } from "@/lib/api";
import { useSession } from "@/lib/session";
import { useToast, errMessage } from "@/components/toast";
import { Badge, Button, Card, CardContent, Spinner } from "@/components/ui";

export default function IntegrationsPage() {
  const { activeWorkspace } = useSession();
  const ws = activeWorkspace?.id;
  const qc = useQueryClient();
  const toast = useToast();
  const { data, isLoading } = useQuery({
    queryKey: ["integrations", ws],
    queryFn: () => integrationApi.list(ws!),
    enabled: !!ws,
  });

  const remove = useMutation({
    mutationFn: (id: string) => integrationApi.remove(ws!, id),
    onSuccess: () => {
      // Deleting an integration cascades to its tools.
      qc.invalidateQueries({ queryKey: ["integrations", ws] });
      qc.invalidateQueries({ queryKey: ["tools", ws] });
      toast.success("Integration deleted");
    },
    onError: (e) => toast.error(errMessage(e, "Could not delete integration")),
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
                <div className="min-w-0">
                  <p className="font-medium">{i.name}</p>
                  <p className="truncate text-sm text-[var(--color-muted-fg)]">{i.base_url || "no base URL"}</p>
                </div>
                <div className="flex shrink-0 items-center gap-3">
                  <Badge tone="primary">{i.source_type}</Badge>
                  <Button
                    variant="ghost"
                    size="icon"
                    aria-label={`Delete ${i.name}`}
                    disabled={remove.isPending}
                    onClick={() => {
                      if (confirm(`Delete "${i.name}" and all of its generated tools? This cannot be undone.`)) {
                        remove.mutate(i.id);
                      }
                    }}
                  >
                    <Trash2 className="h-4 w-4 text-[var(--color-danger)]" />
                  </Button>
                </div>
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
