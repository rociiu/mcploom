"use client";

import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useMemo, useState } from "react";
import { ChevronDown, ChevronRight, Trash2, Settings2 } from "lucide-react";
import { integrationApi, toolApi, type Tool } from "@/lib/api";
import { useSession } from "@/lib/session";
import { useToast, errMessage } from "@/components/toast";
import { Badge, Button, Card, CardContent, Input, Spinner } from "@/components/ui";
import { parseJsonObject } from "@/lib/validation";

const methodTone: Record<string, "success" | "primary" | "danger" | "neutral"> = {
  GET: "success", POST: "primary", PUT: "primary", PATCH: "primary", DELETE: "danger",
};
const PAGE_SIZE = 50;

type FilterMode = "all" | "enabled" | "disabled";

export default function ToolsPage() {
  const { activeWorkspace } = useSession();
  const ws = activeWorkspace?.id;
  const qc = useQueryClient();
  const toast = useToast();

  const [search, setSearch] = useState("");
  const [debouncedSearch, setDebouncedSearch] = useState("");
  const [filterMode, setFilterMode] = useState<FilterMode>("all");
  const [filterIntegration, setFilterIntegration] = useState("");
  const [filterTag, setFilterTag] = useState("");
  const [filterToolSet, setFilterToolSet] = useState("");

  useEffect(() => {
    const integrationID = new URLSearchParams(window.location.search).get("integration_id");
    if (integrationID) setFilterIntegration(integrationID);
  }, []);

  // Debounce the search box so each keystroke doesn't trigger a refetch.
  useEffect(() => {
    const t = setTimeout(() => setDebouncedSearch(search.trim()), 300);
    return () => clearTimeout(t);
  }, [search]);

  const integrations = useQuery({
    queryKey: ["integrations", ws, "tools-filter"],
    queryFn: () => integrationApi.list(ws!, { limit: 500 }),
    enabled: !!ws,
  });

  const { data, isLoading, fetchNextPage, hasNextPage, isFetchingNextPage } = useInfiniteQuery({
    queryKey: ["tools", ws, "pages", debouncedSearch],
    queryFn: ({ pageParam }) =>
      toolApi.list(ws!, { limit: PAGE_SIZE, offset: pageParam, q: debouncedSearch || undefined }),
    initialPageParam: 0,
    getNextPageParam: (last, pages) =>
      last.tools.length === PAGE_SIZE ? pages.length * PAGE_SIZE : undefined,
    enabled: !!ws,
  });

  const update = useMutation({
    mutationFn: (v: { id: string; patch: Partial<Pick<Tool, "name" | "description" | "enabled" | "tags" | "tool_set" | "response_shape" | "retry">> }) =>
      toolApi.update(ws!, v.id, v.patch),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["tools", ws] }),
    onError: (e) => toast.error(errMessage(e, "Could not update tool")),
  });

  const remove = useMutation({
    mutationFn: (id: string) => toolApi.remove(ws!, id),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["tools", ws] });
      toast.success("Tool deleted");
    },
    onError: (e) => toast.error(errMessage(e, "Could not delete tool")),
  });

  const allTools = useMemo(() => data?.pages.flatMap((p) => p.tools) ?? [], [data]);
  const integrationOptions = integrations.data?.integrations ?? [];
  const integrationNames = useMemo(() => {
    return new Map(integrationOptions.map((i) => [i.id, i.name]));
  }, [integrationOptions]);

  const toolSets = useMemo(() => {
    const seen = new Set<string>();
    allTools.forEach((t) => { if (t.tool_set) seen.add(t.tool_set); });
    return Array.from(seen).sort();
  }, [allTools]);

  const allTags = useMemo(() => {
    const seen = new Set<string>();
    allTools.forEach((t) => t.tags?.forEach((tag) => seen.add(tag)));
    return Array.from(seen).sort();
  }, [allTools]);

  // Name search is handled server-side (the `q` query param); the remaining
  // filters narrow the already-loaded pages on the client.
  const filtered = useMemo(() => {
    return allTools.filter((t) => {
      if (filterMode === "enabled" && !t.enabled) return false;
      if (filterMode === "disabled" && t.enabled) return false;
      if (filterIntegration && t.integration_id !== filterIntegration) return false;
      if (filterTag && !t.tags?.includes(filterTag)) return false;
      if (filterToolSet && t.tool_set !== filterToolSet) return false;
      return true;
    });
  }, [allTools, filterMode, filterIntegration, filterTag, filterToolSet]);

  if (!ws) return <p className="text-sm text-[var(--color-muted-fg)]">Select a workspace first.</p>;

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold tracking-tight">Tools</h1>
        <p className="text-sm text-[var(--color-muted-fg)]">
          Generated from your integrations. Changes are reflected on the MCP endpoint immediately.
        </p>
      </div>

      <div className="flex flex-wrap items-center gap-3">
        <Input
          className="w-56"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          placeholder="Search tool name…"
        />
        <div className="flex gap-1">
          {(["all", "enabled", "disabled"] as FilterMode[]).map((m) => (
            <Button key={m} size="sm" variant={filterMode === m ? "primary" : "outline"} onClick={() => setFilterMode(m)}>
              {m.charAt(0).toUpperCase() + m.slice(1)}
            </Button>
          ))}
        </div>
        {integrationOptions.length > 0 && (
          <select
            className="rounded-[var(--radius)] border bg-[var(--color-bg)] px-2 py-1 text-sm"
            value={filterIntegration}
            onChange={(e) => setFilterIntegration(e.target.value)}
          >
            <option value="">All integrations</option>
            {integrationOptions.map((i) => <option key={i.id} value={i.id}>{i.name}</option>)}
          </select>
        )}
        {toolSets.length > 0 && (
          <select
            className="rounded-[var(--radius)] border bg-[var(--color-bg)] px-2 py-1 text-sm"
            value={filterToolSet}
            onChange={(e) => setFilterToolSet(e.target.value)}
          >
            <option value="">All tool sets</option>
            {toolSets.map((ts) => <option key={ts} value={ts}>{ts}</option>)}
          </select>
        )}
        {allTags.length > 0 && (
          <select
            className="rounded-[var(--radius)] border bg-[var(--color-bg)] px-2 py-1 text-sm"
            value={filterTag}
            onChange={(e) => setFilterTag(e.target.value)}
          >
            <option value="">All tags</option>
            {allTags.map((tag) => <option key={tag} value={tag}>{tag}</option>)}
          </select>
        )}
        {(search || filterIntegration || filterToolSet || filterTag || filterMode !== "all") && (
          <Button size="sm" variant="ghost" onClick={() => { setSearch(""); setFilterMode("all"); setFilterIntegration(""); setFilterTag(""); setFilterToolSet(""); }}>
            Clear filters
          </Button>
        )}
        <span className="ml-auto text-sm text-[var(--color-muted-fg)]">{filtered.length} / {allTools.length} tools</span>
      </div>

      {isLoading ? (
        <Spinner />
      ) : filtered.length ? (
        <div className="space-y-2">
          {filtered.map((t) => (
            <ToolRow
              key={t.id}
              tool={t}
              integrationName={integrationNames.get(t.integration_id)}
              allTags={allTags}
              onUpdate={(patch) => update.mutate({ id: t.id, patch })}
              onDelete={() => {
                if (confirm(`Delete tool "${t.name}"? It will be removed from the MCP endpoint.`)) {
                  remove.mutate(t.id);
                }
              }}
            />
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
        <Card><CardContent className="py-12 text-center text-sm text-[var(--color-muted-fg)]">
          No tools matching the current filters.
        </CardContent></Card>
      )}
    </div>
  );
}

function ToolRow({
  tool,
  integrationName,
  allTags,
  onUpdate,
  onDelete,
}: {
  tool: Tool;
  integrationName?: string;
  allTags: string[];
  onUpdate: (p: Partial<Pick<Tool, "name" | "description" | "enabled" | "tags" | "tool_set" | "response_shape" | "retry">>) => void;
  onDelete: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [editing, setEditing] = useState(false);
  const [name, setName] = useState(tool.name);
  const [description, setDescription] = useState(tool.description);
  const [toolSet, setToolSet] = useState(tool.tool_set ?? "");
  const [tags, setTags] = useState<string[]>(tool.tags ?? []);
  const [tagInput, setTagInput] = useState("");
  const [respShapeJson, setRespShapeJson] = useState(
    tool.response_shape ? JSON.stringify(tool.response_shape, null, 2) : "",
  );
  const [retryJson, setRetryJson] = useState(
    tool.retry ? JSON.stringify(tool.retry, null, 2) : "",
  );
  const [showCuration, setShowCuration] = useState(false);
  const toast = useToast();

  return (
    <Card>
      <CardContent className="py-3">
        <div className="flex items-center gap-3">
          <button onClick={() => setOpen((o) => !o)} aria-label="Expand" className="text-[var(--color-muted-fg)]">
            {open ? <ChevronDown className="h-4 w-4" /> : <ChevronRight className="h-4 w-4" />}
          </button>
          <Badge tone={methodTone[tool.method] ?? "neutral"}>{tool.method}</Badge>
          <div className="min-w-0 flex-1">
            <code className="font-medium">{tool.name}</code>
            <p className="truncate text-sm text-[var(--color-muted-fg)]">{tool.description || tool.path_template}</p>
          </div>
          {integrationName && <Badge tone="neutral">{integrationName}</Badge>}
          {tool.tool_set && <Badge tone="neutral">{tool.tool_set}</Badge>}
          {tool.tags?.map((tag) => (
            <Badge key={tag} tone="primary" className="text-xs">{tag}</Badge>
          ))}
          <label className="flex cursor-pointer items-center gap-2 text-sm">
            <input
              type="checkbox"
              checked={tool.enabled}
              onChange={(e) => onUpdate({ enabled: e.target.checked })}
            />
            {tool.enabled ? "Enabled" : "Disabled"}
          </label>
        </div>

        {open && (
          <div className="mt-4 space-y-4 border-t pt-4">
            {editing ? (
              <div className="space-y-3">
                <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="Tool name" />
                <Input value={description} onChange={(e) => setDescription(e.target.value)} placeholder="Description" />
                <div className="flex gap-2">
                  <Button size="sm" onClick={() => { onUpdate({ name, description }); setEditing(false); }}>Save</Button>
                  <Button size="sm" variant="ghost" onClick={() => setEditing(false)}>Cancel</Button>
                </div>
              </div>
            ) : (
              <div className="flex flex-wrap gap-2">
                <Button size="sm" variant="outline" onClick={() => setEditing(true)}>Rename / edit description</Button>
                <Button size="sm" variant="outline" onClick={() => setShowCuration(!showCuration)}>
                  <Settings2 className="h-3 w-3" /> Curation
                </Button>
                <Button size="sm" variant="ghost" onClick={onDelete}>
                  <Trash2 className="h-4 w-4 text-[var(--color-danger)]" /> Delete
                </Button>
              </div>
            )}

            {showCuration && (
              <div className="space-y-3 rounded-[var(--radius)] border bg-[var(--color-muted)]/35 p-4">
                <p className="text-xs font-medium text-[var(--color-muted-fg)]">Curation</p>
                <div className="grid gap-3 sm:grid-cols-2">
                  <div>
                    <label className="mb-1 block text-xs text-[var(--color-muted-fg)]">Tool set</label>
                    <Input
                      value={toolSet}
                      onChange={(e) => setToolSet(e.target.value)}
                      placeholder="e.g. core, admin"
                      onBlur={() => onUpdate({ tool_set: toolSet || undefined })}
                    />
                  </div>
                  <div>
                    <label className="mb-1 block text-xs text-[var(--color-muted-fg)]">Tags</label>
                    <div className="flex flex-wrap gap-1 mb-1">
                      {tags.map((tag) => (
                        <Badge key={tag} tone="primary" className="text-xs cursor-pointer" onClick={() => setTags(tags.filter((t) => t !== tag))}>
                          {tag} ×
                        </Badge>
                      ))}
                    </div>
                    <div className="flex gap-1">
                      <input
                        className="flex-1 rounded-[var(--radius)] border bg-[var(--color-bg)] px-2 py-1 text-sm"
                        value={tagInput}
                        onChange={(e) => setTagInput(e.target.value)}
                        onKeyDown={(e) => {
                          if (e.key === "Enter" && tagInput.trim()) {
                            e.preventDefault();
                            if (!tags.includes(tagInput.trim())) setTags([...tags, tagInput.trim()]);
                            setTagInput("");
                          }
                        }}
                        placeholder="Add tag and press Enter"
                        list="tag-suggestions"
                      />
                      <datalist id="tag-suggestions">
                        {allTags.filter((t) => !tags.includes(t)).map((t) => <option key={t} value={t} />)}
                      </datalist>
                      <Button size="sm" variant="outline" onClick={() => {
                        if (tagInput.trim() && !tags.includes(tagInput.trim())) {
                          setTags([...tags, tagInput.trim()]);
                          setTagInput("");
                        }
                      }}>Add</Button>
                    </div>
                  </div>
                </div>
                <div>
                  <label className="mb-1 block text-xs text-[var(--color-muted-fg)]">Response shape (JSON)</label>
                  <textarea
                    className="w-full rounded-[var(--radius)] border bg-[var(--color-bg)] p-2 text-xs font-mono"
                    rows={4}
                    value={respShapeJson}
                    onChange={(e) => setRespShapeJson(e.target.value)}
                    placeholder={'{"max_tokens": 1000, "jsonpath": "$.data.items", "strip_fields": ["metadata"]}'}
                  />
                  <Button size="sm" variant="outline" className="mt-1" onClick={() => {
                    try {
                      const parsed = respShapeJson.trim() ? parseJsonObject(respShapeJson, "Response shape") : undefined;
                      onUpdate({ response_shape: parsed as Tool["response_shape"] });
                      toast.success("Response shape saved");
                    } catch (e) {
                      toast.error(errMessage(e, "Invalid response shape"));
                    }
                  }}>Save response shape</Button>
                </div>
                <div>
                  <label className="mb-1 block text-xs text-[var(--color-muted-fg)]">Retry config (JSON)</label>
                  <textarea
                    className="w-full rounded-[var(--radius)] border bg-[var(--color-bg)] p-2 text-xs font-mono"
                    rows={3}
                    value={retryJson}
                    onChange={(e) => setRetryJson(e.target.value)}
                    placeholder={'{"max_attempts": 3, "initial_delay_ms": 200}'}
                  />
                  <Button size="sm" variant="outline" className="mt-1" onClick={() => {
                    try {
                      const parsed = retryJson.trim() ? parseJsonObject(retryJson, "Retry config") : undefined;
                      onUpdate({ retry: parsed as Tool["retry"] });
                      toast.success("Retry config saved");
                    } catch (e) {
                      toast.error(errMessage(e, "Invalid retry config"));
                    }
                  }}>Save retry config</Button>
                </div>
                <Button size="sm" variant="ghost" className="text-xs" onClick={() => setShowCuration(false)}>Collapse</Button>
              </div>
            )}

            <div>
              <p className="mb-1 text-xs font-medium text-[var(--color-muted-fg)]">Input schema</p>
              <pre className="max-h-64 overflow-auto rounded-[var(--radius)] border bg-[var(--color-muted)] p-3 text-xs">
                {JSON.stringify(tool.input_schema, null, 2)}
              </pre>
            </div>
          </div>
        )}
      </CardContent>
    </Card>
  );
}
