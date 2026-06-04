"use client";

import { useInfiniteQuery, useQueryClient, useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { ChevronDown, ChevronRight, Trash2 } from "lucide-react";
import { toolApi, type Tool } from "@/lib/api";
import { useSession } from "@/lib/session";
import { useToast, errMessage } from "@/components/toast";
import { Badge, Button, Card, CardContent, Input, Spinner } from "@/components/ui";

const methodTone: Record<string, "success" | "primary" | "danger" | "neutral"> = {
  GET: "success", POST: "primary", PUT: "primary", PATCH: "primary", DELETE: "danger",
};
const PAGE_SIZE = 50;

export default function ToolsPage() {
  const { activeWorkspace } = useSession();
  const ws = activeWorkspace?.id;
  const qc = useQueryClient();
  const toast = useToast();

  const { data, isLoading, fetchNextPage, hasNextPage, isFetchingNextPage } = useInfiniteQuery({
    queryKey: ["tools", ws, "pages"],
    queryFn: ({ pageParam }) => toolApi.list(ws!, { limit: PAGE_SIZE, offset: pageParam }),
    initialPageParam: 0,
    getNextPageParam: (last, pages) =>
      last.tools.length === PAGE_SIZE ? pages.length * PAGE_SIZE : undefined,
    enabled: !!ws,
  });

  const update = useMutation({
    mutationFn: (v: { id: string; patch: Partial<Pick<Tool, "name" | "description" | "enabled">> }) =>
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

  if (!ws) return <p className="text-sm text-[var(--color-muted-fg)]">Select a workspace first.</p>;
  const tools = data?.pages.flatMap((page) => page.tools) ?? [];

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold tracking-tight">Tools</h1>
        <p className="text-sm text-[var(--color-muted-fg)]">
          Generated from your integrations. Changes are reflected on the MCP endpoint immediately.
        </p>
      </div>

      {isLoading ? <Spinner /> : tools.length ? (
        <div className="space-y-2">
          {tools.map((t) => (
            <ToolRow
              key={t.id}
              tool={t}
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
          No tools yet — import a spec from the Integrations page.
        </CardContent></Card>
      )}
    </div>
  );
}

function ToolRow({
  tool,
  onUpdate,
  onDelete,
}: {
  tool: Tool;
  onUpdate: (p: Partial<Pick<Tool, "name" | "description" | "enabled">>) => void;
  onDelete: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [editing, setEditing] = useState(false);
  const [name, setName] = useState(tool.name);
  const [description, setDescription] = useState(tool.description);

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
              <div className="flex gap-2">
                <Button size="sm" variant="outline" onClick={() => setEditing(true)}>Rename / edit description</Button>
                <Button size="sm" variant="ghost" onClick={onDelete}>
                  <Trash2 className="h-4 w-4 text-[var(--color-danger)]" /> Delete
                </Button>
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
