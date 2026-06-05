"use client";

import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useMemo, useState } from "react";
import {
  Plug, RefreshCw, Trash2, ChevronRight, Search, Wrench, ArrowUpRight, Clock, Globe, Pencil,
} from "lucide-react";
import { integrationApi, toolApi, type SpecDiff, type Integration, type Tool } from "@/lib/api";
import { useSession } from "@/lib/session";
import { useToast, errMessage } from "@/components/toast";
import { Badge, Button, Card, CardContent, Input, Spinner } from "@/components/ui";
import { cn } from "@/lib/utils";

function diffSummary(d: SpecDiff): string {
  return `${d.added.length} added, ${d.changed.length} changed, ${d.removed.length} removed (${d.unchanged} unchanged)`;
}

function relTime(iso?: string): string | null {
  if (!iso) return null;
  const diff = Date.now() - new Date(iso).getTime();
  const d = Math.floor(diff / 86400000);
  if (d > 0) return `${d}d ago`;
  const h = Math.floor(diff / 3600000);
  if (h > 0) return `${h}h ago`;
  const m = Math.floor(diff / 60000);
  return m > 0 ? `${m}m ago` : "just now";
}

const PAGE_SIZE = 50;

export default function IntegrationsPage() {
  const { activeWorkspace } = useSession();
  const ws = activeWorkspace?.id;
  const qc = useQueryClient();
  const toast = useToast();
  const [query, setQuery] = useState("");

  const integrationsQ = useInfiniteQuery({
    queryKey: ["integrations", ws, "pages"],
    queryFn: ({ pageParam }) => integrationApi.list(ws!, { limit: PAGE_SIZE, offset: pageParam }),
    initialPageParam: 0,
    getNextPageParam: (last, pages) =>
      last.integrations.length === PAGE_SIZE ? pages.length * PAGE_SIZE : undefined,
    enabled: !!ws,
  });

  // One tools fetch powers per-integration counts and the expandable tool lists.
  const toolsQ = useQuery({
    queryKey: ["tools", ws, "all"],
    queryFn: () => toolApi.list(ws!, { limit: 500 }),
    enabled: !!ws,
  });
  const toolsByIntegration = useMemo(() => {
    const map = new Map<string, Tool[]>();
    for (const t of toolsQ.data?.tools ?? []) {
      const arr = map.get(t.integration_id) ?? [];
      arr.push(t);
      map.set(t.integration_id, arr);
    }
    return map;
  }, [toolsQ.data]);

  const remove = useMutation({
    mutationFn: (id: string) => integrationApi.remove(ws!, id),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["integrations", ws] });
      qc.invalidateQueries({ queryKey: ["tools", ws] });
      toast.success("Integration deleted");
    },
    onError: (e) => toast.error(errMessage(e, "Could not delete integration")),
  });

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

  const all = integrationsQ.data?.pages.flatMap((p) => p.integrations) ?? [];
  const integrations = query.trim()
    ? all.filter((i) => i.name.toLowerCase().includes(query.trim().toLowerCase()))
    : all;

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight">Integrations</h1>
          <p className="text-sm text-[var(--color-muted-fg)]">Connect a REST or GraphQL API and generate MCP tools.</p>
        </div>
        <Link href="/dashboard/integrations/new"><Button>New integration</Button></Link>
      </div>

      {all.length > 0 && (
        <div className="relative max-w-sm">
          <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--color-muted-fg)]" />
          <Input
            className="pl-9"
            placeholder="Search integrations…"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
        </div>
      )}

      {integrationsQ.isLoading ? (
        <Spinner />
      ) : integrations.length ? (
        <div className="space-y-3">
          {integrations.map((i) => (
            <IntegrationRow
              key={i.id}
              integration={i}
              tools={toolsByIntegration.get(i.id) ?? []}
              toolsLoading={toolsQ.isLoading}
              onResync={() => resync.mutate(i.id)}
              resyncing={resync.isPending}
              onDelete={() => {
                if (confirm(`Delete "${i.name}" and all of its generated tools? This cannot be undone.`)) {
                  remove.mutate(i.id);
                }
              }}
              deleting={remove.isPending}
            />
          ))}
          {integrationsQ.hasNextPage && !query && (
            <div className="flex justify-center pt-2">
              <Button variant="outline" onClick={() => integrationsQ.fetchNextPage()} disabled={integrationsQ.isFetchingNextPage}>
                {integrationsQ.isFetchingNextPage ? <Spinner /> : "Load more"}
              </Button>
            </div>
          )}
        </div>
      ) : all.length ? (
        <p className="py-10 text-center text-sm text-[var(--color-muted-fg)]">No integrations match “{query}”.</p>
      ) : (
        <Card>
          <CardContent className="flex flex-col items-center gap-3 py-16 text-center">
            <Plug className="h-8 w-8 text-[var(--color-muted-fg)]" />
            <p className="font-medium">No integrations yet</p>
            <p className="max-w-sm text-sm text-[var(--color-muted-fg)]">
              Import an OpenAPI or GraphQL spec to automatically generate MCP tools.
            </p>
            <Link href="/dashboard/integrations/new"><Button>Create your first</Button></Link>
          </CardContent>
        </Card>
      )}
    </div>
  );
}

function IntegrationRow({
  integration: i,
  tools,
  toolsLoading,
  onResync,
  resyncing,
  onDelete,
  deleting,
}: {
  integration: Integration;
  tools: Tool[];
  toolsLoading: boolean;
  onResync: () => void;
  resyncing: boolean;
  onDelete: () => void;
  deleting: boolean;
}) {
  const [open, setOpen] = useState(false);
  const enabled = tools.filter((t) => t.enabled).length;
  const synced = relTime(i.spec_synced_at);

  return (
    <Card>
      {/* Header row: a toggle button on the left, action buttons as siblings
          (never nested inside the toggle — that would be invalid HTML). */}
      <div className="flex items-center gap-3 px-5 py-4">
        <button
          onClick={() => setOpen((o) => !o)}
          aria-expanded={open}
          className="flex min-w-0 flex-1 items-center gap-3 text-left"
        >
          <ChevronRight className={cn("h-4 w-4 shrink-0 text-[var(--color-muted-fg)] transition-transform", open && "rotate-90")} />
          <span className="grid h-9 w-9 shrink-0 place-items-center rounded-[var(--radius)] bg-[var(--color-muted)] text-[var(--color-muted-fg)]">
            <Plug className="h-4 w-4" />
          </span>
          <span className="min-w-0 flex-1">
            <span className="flex items-center gap-2">
              <span className="truncate font-medium">{i.name}</span>
              <Badge tone="primary">{i.source_type}</Badge>
            </span>
            <span className="mt-0.5 flex flex-wrap items-center gap-x-3 gap-y-0.5 text-xs text-[var(--color-muted-fg)]">
              <span className="inline-flex items-center gap-1">
                <Wrench className="h-3 w-3" />
                {toolsLoading ? "…" : `${tools.length} tool${tools.length === 1 ? "" : "s"} · ${enabled} enabled`}
              </span>
              {i.base_url && (
                <span className="inline-flex max-w-[20rem] items-center gap-1 truncate">
                  <Globe className="h-3 w-3 shrink-0" />
                  <span className="truncate">{i.base_url}</span>
                </span>
              )}
              {synced && (
                <span className="inline-flex items-center gap-1"><Clock className="h-3 w-3" />synced {synced}</span>
              )}
            </span>
          </span>
        </button>
        <span className="flex shrink-0 items-center gap-1">
          <Link
            href={`/dashboard/integrations/${i.id}`}
            aria-label={`Edit ${i.name}`}
            title="Edit integration"
            className="inline-flex h-9 w-9 items-center justify-center rounded-[var(--radius)] hover:bg-[var(--color-muted)]"
          >
            <Pencil className="h-4 w-4" />
          </Link>
          {i.spec_url && (
            <Button
              variant="ghost" size="icon"
              aria-label={`Re-sync ${i.name}`} title="Check for spec changes and re-sync"
              disabled={resyncing} onClick={onResync}
            >
              <RefreshCw className={cn("h-4 w-4", resyncing && "animate-spin")} />
            </Button>
          )}
          <Button
            variant="ghost" size="icon"
            aria-label={`Delete ${i.name}`} title="Delete integration"
            disabled={deleting} onClick={onDelete}
          >
            <Trash2 className="h-4 w-4 text-[var(--color-danger)]" />
          </Button>
        </span>
      </div>

      {/* Expanded: the integration's tools. */}
      {open && (
        <div className="border-t px-5 py-3">
          {toolsLoading ? (
            <Spinner />
          ) : tools.length ? (
            <>
              <ul className="max-h-72 space-y-0.5 overflow-y-auto">
                {tools.map((t) => (
                  <li key={t.id} className="flex items-center gap-3 rounded-[var(--radius)] px-2 py-1.5 text-sm hover:bg-[var(--color-muted)]">
                    <span className="w-14 shrink-0 font-mono text-[11px] uppercase text-[var(--color-muted-fg)]">{t.method}</span>
                    <code className="min-w-0 flex-1 truncate">{t.name}</code>
                    <span
                      className={cn(
                        "inline-flex items-center gap-1.5 text-xs",
                        t.enabled ? "text-[var(--color-success)]" : "text-[var(--color-muted-fg)]",
                      )}
                    >
                      <span className={cn("h-1.5 w-1.5 rounded-full", t.enabled ? "bg-[var(--color-success)]" : "bg-[var(--color-muted-fg)]")} />
                      {t.enabled ? "enabled" : "disabled"}
                    </span>
                  </li>
                ))}
              </ul>
              <div className="mt-2 flex justify-end">
                <Link href={`/dashboard/tools?integration_id=${i.id}`} className="inline-flex items-center gap-1 text-xs font-medium text-[var(--color-primary)] hover:underline">
                  Manage in Tools <ArrowUpRight className="h-3 w-3" />
                </Link>
              </div>
            </>
          ) : (
            <p className="py-2 text-sm text-[var(--color-muted-fg)]">
              No tools generated yet — import a spec for this integration.
            </p>
          )}
        </div>
      )}
    </Card>
  );
}
