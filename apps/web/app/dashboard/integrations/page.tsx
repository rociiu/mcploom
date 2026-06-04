"use client";

import { useInfiniteQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { Plug, RefreshCw, Trash2 } from "lucide-react";
import { integrationApi, type SpecDiff } from "@/lib/api";
import { useSession } from "@/lib/session";
import { useToast, errMessage } from "@/components/toast";
import { Badge, Button, Card, CardContent, Spinner } from "@/components/ui";

function diffSummary(d: SpecDiff): string {
  return `${d.added.length} added, ${d.changed.length} changed, ${d.removed.length} removed (${d.unchanged} unchanged)`;
}

const PAGE_SIZE = 50;

export default function IntegrationsPage() {
  const { activeWorkspace } = useSession();
  const ws = activeWorkspace?.id;
  const qc = useQueryClient();
  const toast = useToast();
  const { data, isLoading, fetchNextPage, hasNextPage, isFetchingNextPage } = useInfiniteQuery({
    queryKey: ["integrations", ws, "pages"],
    queryFn: ({ pageParam }) => integrationApi.list(ws!, { limit: PAGE_SIZE, offset: pageParam }),
    initialPageParam: 0,
    getNextPageParam: (last, pages) =>
      last.integrations.length === PAGE_SIZE ? pages.length * PAGE_SIZE : undefined,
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

  // Re-sync: first preview the diff, confirm, then apply (preserving curation).
  const resync = useMutation({
    mutationFn: async (id: string) => {
      const { diff, has_changes } = await integrationApi.specDiff(ws!, id);
      if (!has_changes) {
        toast.success("Already up to date — no drift detected");
        return;
      }
      if (!confirm(`Re-sync will apply: ${diffSummary(diff)}.\nTool curation (enabled, tags, response shaping) is preserved. Continue?`)) {
        return;
      }
      const res = await integrationApi.specResync(ws!, id);
      toast.success(`Re-synced: ${diffSummary(res.diff)}`);
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["tools", ws] });
      qc.invalidateQueries({ queryKey: ["integrations", ws] });
    },
    onError: (e) => toast.error(errMessage(e, "Could not re-sync spec")),
  });

  const integrations = data?.pages.flatMap((page) => page.integrations) ?? [];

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
      ) : integrations.length ? (
        <div className="space-y-3">
          {integrations.map((i) => (
            <Card key={i.id}>
              <CardContent className="flex items-center justify-between py-4">
                <div className="min-w-0">
                  <p className="font-medium">{i.name}</p>
                  <p className="truncate text-sm text-[var(--color-muted-fg)]">{i.base_url || "no base URL"}</p>
                </div>
                <div className="flex shrink-0 items-center gap-3">
                  <Badge tone="primary">{i.source_type}</Badge>
                  {i.spec_url && (
                    <Button
                      variant="ghost"
                      size="icon"
                      aria-label={`Re-sync ${i.name}`}
                      title="Check for spec changes and re-sync"
                      disabled={resync.isPending}
                      onClick={() => resync.mutate(i.id)}
                    >
                      <RefreshCw className={`h-4 w-4 ${resync.isPending ? "animate-spin" : ""}`} />
                    </Button>
                  )}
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
          {hasNextPage && (
            <div className="flex justify-center pt-2">
              <Button variant="outline" onClick={() => fetchNextPage()} disabled={isFetchingNextPage}>
                {isFetchingNextPage ? <Spinner /> : "Load more"}
              </Button>
            </div>
          )}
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
