"use client";

import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { useEffect, useRef, useState, useMemo } from "react";
import { Check, ChevronsUpDown, Search } from "lucide-react";
import { integrationApi, toolApi, type RunResult, type Tool } from "@/lib/api";
import { useSession } from "@/lib/session";
import { Badge, Button, Card, CardContent, CardHeader, CardTitle, Spinner } from "@/components/ui";
import { SchemaForm, hasObjectProperties } from "@/components/schema-form";
import { cn } from "@/lib/utils";
import { parseJsonObject } from "@/lib/validation";

const PLAYGROUND_PAGE_SIZE = 100;

export default function PlaygroundPage() {
  const { activeWorkspace } = useSession();
  const ws = activeWorkspace?.id;

  const [search, setSearch] = useState("");
  const [debouncedSearch, setDebouncedSearch] = useState("");
  const [filterIntegration, setFilterIntegration] = useState("");

  // Debounce the combobox search so each keystroke doesn't trigger a refetch.
  useEffect(() => {
    const t = setTimeout(() => setDebouncedSearch(search.trim()), 300);
    return () => clearTimeout(t);
  }, [search]);

  const integrations = useQuery({
    queryKey: ["integrations", ws, "playground-filter"],
    queryFn: () => integrationApi.list(ws!, { limit: 500 }),
    enabled: !!ws,
  });

  const { data, isFetching, fetchNextPage, hasNextPage, isFetchingNextPage } = useInfiniteQuery({
    queryKey: ["tools", ws, "playground", debouncedSearch],
    queryFn: ({ pageParam }) =>
      toolApi.list(ws!, { limit: PLAYGROUND_PAGE_SIZE, offset: pageParam, q: debouncedSearch || undefined }),
    initialPageParam: 0,
    getNextPageParam: (last, pages) =>
      last.tools.length === PLAYGROUND_PAGE_SIZE ? pages.length * PLAYGROUND_PAGE_SIZE : undefined,
    enabled: !!ws,
  });

  const allTools = useMemo(() => {
    let tools = data?.pages.flatMap((p) => p.tools) ?? [];
    if (filterIntegration) tools = tools.filter((t) => t.integration_id === filterIntegration);
    return tools;
  }, [data, filterIntegration]);

  const [selected, setSelected] = useState<Tool | null>(null);
  const [mode, setMode] = useState<"form" | "json">("form");
  const [formArgs, setFormArgs] = useState<Record<string, unknown>>({});
  const [args, setArgs] = useState("{\n  \n}");
  const [running, setRunning] = useState(false);
  const [result, setResult] = useState<RunResult | null>(null);
  const [error, setError] = useState<string | null>(null);

  if (!ws) return <p className="text-sm text-[var(--color-muted-fg)]">Select a workspace first.</p>;

  function selectTool(t: Tool | null) {
    setSelected(t);
    setResult(null);
    setError(null);
    setFormArgs({});
    setArgs("{\n  \n}");
    // Default to the structured form when the schema describes object properties.
    setMode(t && hasObjectProperties(t.input_schema) ? "form" : "json");
  }

  async function run() {
    if (!selected) return;
    setRunning(true); setError(null); setResult(null);
    try {
      let parsed: Record<string, unknown> = {};
      if (mode === "json") {
        parsed = parseJsonObject(args, "Arguments");
      } else {
        parsed = formArgs;
      }
      const { result } = await toolApi.run(ws!, selected.id, parsed);
      setResult(result);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Run failed");
    } finally {
      setRunning(false);
    }
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold tracking-tight">Playground</h1>
        <p className="text-sm text-[var(--color-muted-fg)]">Execute tools exactly as an agent would.</p>
      </div>

      <div className="grid gap-6 lg:grid-cols-2">
        <Card>
          <CardHeader><CardTitle>Request</CardTitle></CardHeader>
          <CardContent className="space-y-4">
            {integrations.data?.integrations && integrations.data.integrations.length > 0 && (
              <select
                className="w-full rounded-[var(--radius)] border bg-transparent px-3 py-2 text-sm"
                value={filterIntegration}
                onChange={(e) => setFilterIntegration(e.target.value)}
              >
                <option value="">All integrations</option>
                {integrations.data.integrations.map((i) => (
                  <option key={i.id} value={i.id}>{i.name}</option>
                ))}
              </select>
            )}
            <ToolCombobox
              tools={allTools}
              selected={selected}
              onSelect={selectTool}
              search={search}
              onSearchChange={setSearch}
              loading={isFetching && !isFetchingNextPage}
            />

            {hasNextPage && (
              <Button variant="outline" size="sm" onClick={() => fetchNextPage()} disabled={isFetchingNextPage} className="w-full">
                {isFetchingNextPage ? <Spinner /> : `Load more tools${allTools.length ? ` (${allTools.length} loaded)` : ""}`}
              </Button>
            )}

            {selected && (
              <>
                <div className="flex items-center justify-between">
                  <p className="text-xs font-medium text-[var(--color-muted-fg)]">Arguments</p>
                  <div className="flex rounded-[var(--radius)] border p-0.5 text-xs">
                    {(["form", "json"] as const).map((m) => (
                      <button
                        key={m}
                        onClick={() => setMode(m)}
                        className={cn(
                          "rounded px-2 py-0.5 capitalize",
                          mode === m ? "bg-[var(--color-muted)] font-medium" : "text-[var(--color-muted-fg)]",
                        )}
                      >
                        {m === "json" ? "Raw JSON" : "Form"}
                      </button>
                    ))}
                  </div>
                </div>

                {mode === "form" ? (
                  <SchemaForm schema={selected.input_schema} values={formArgs} onChange={setFormArgs} />
                ) : (
                  <textarea
                    className="h-40 w-full rounded-[var(--radius)] border bg-transparent p-3 font-mono text-xs focus:outline-none focus:ring-2 focus:ring-[var(--color-primary)]"
                    value={args}
                    onChange={(e) => setArgs(e.target.value)}
                  />
                )}

                <details>
                  <summary className="cursor-pointer text-xs text-[var(--color-muted-fg)]">Input schema</summary>
                  <pre className="mt-2 max-h-40 overflow-auto rounded-[var(--radius)] border bg-[var(--color-muted)] p-3 text-xs">
                    {JSON.stringify(selected.input_schema, null, 2)}
                  </pre>
                </details>

                <Button onClick={run} disabled={running}>{running ? <Spinner /> : "Run tool"}</Button>
              </>
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader><CardTitle>Response</CardTitle></CardHeader>
          <CardContent className="space-y-4">
            {error && <p className="text-sm text-[var(--color-danger)]">{error}</p>}
            {!result && !error && <p className="text-sm text-[var(--color-muted-fg)]">Run a tool to see the response.</p>}
            {result && (
              <>
                <div className="flex items-center gap-3 text-sm">
                  <Badge tone={result.status_code >= 200 && result.status_code < 300 ? "success" : "danger"}>
                    HTTP {result.status_code}
                  </Badge>
                  <span className="text-[var(--color-muted-fg)]">{result.latency_ms} ms</span>
                </div>
                <div>
                  <p className="mb-1 text-xs font-medium text-[var(--color-muted-fg)]">
                    {result.request.method} {result.request.url}
                  </p>
                </div>
                <div>
                  <p className="mb-1 text-xs font-medium text-[var(--color-muted-fg)]">Body</p>
                  <pre className="max-h-72 overflow-auto rounded-[var(--radius)] border bg-[var(--color-muted)] p-3 text-xs">
                    {result.body !== undefined
                      ? JSON.stringify(result.body, null, 2)
                      : (result.raw_body ?? "(empty)")}
                  </pre>
                </div>
                <details>
                  <summary className="cursor-pointer text-xs text-[var(--color-muted-fg)]">Response headers</summary>
                  <pre className="mt-2 max-h-40 overflow-auto rounded-[var(--radius)] border bg-[var(--color-muted)] p-3 text-xs">
                    {JSON.stringify(result.headers, null, 2)}
                  </pre>
                </details>
              </>
            )}
          </CardContent>
        </Card>
      </div>
    </div>
  );
}

// ToolCombobox is a searchable select. The search box filters tools server-side
// via the `q` query param (the parent owns the search state and refetch), so it
// renders whatever tools it is given without filtering locally.
function ToolCombobox({
  tools,
  selected,
  onSelect,
  search,
  onSearchChange,
  loading,
}: {
  tools: Tool[];
  selected: Tool | null;
  onSelect: (t: Tool | null) => void;
  search: string;
  onSearchChange: (v: string) => void;
  loading?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(0);
  const ref = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (!open) return;
    function onClick(e: MouseEvent) {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false);
    }
    document.addEventListener("mousedown", onClick);
    return () => document.removeEventListener("mousedown", onClick);
  }, [open]);

  useEffect(() => {
    if (open) inputRef.current?.focus();
  }, [open]);

  useEffect(() => setActive(0), [tools]);

  function choose(t: Tool) {
    onSelect(t);
    setOpen(false);
  }

  function onKeyDown(e: React.KeyboardEvent) {
    if (e.key === "ArrowDown") {
      e.preventDefault();
      setActive((a) => Math.min(a + 1, tools.length - 1));
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      setActive((a) => Math.max(a - 1, 0));
    } else if (e.key === "Enter") {
      e.preventDefault();
      if (tools[active]) choose(tools[active]);
    } else if (e.key === "Escape") {
      setOpen(false);
    }
  }

  return (
    <div ref={ref} className="relative">
      <button
        type="button"
        onClick={() => setOpen((o) => !o)}
        className="flex h-10 w-full items-center justify-between gap-2 rounded-[var(--radius)] border bg-transparent px-3 text-sm focus:outline-none focus:ring-2 focus:ring-[var(--color-primary)]"
      >
        <span className={selected ? "" : "text-[var(--color-muted-fg)]"}>
          {selected ? `${selected.method} · ${selected.name}` : "Select a tool…"}
        </span>
        <ChevronsUpDown className="h-4 w-4 shrink-0 text-[var(--color-muted-fg)]" />
      </button>

      {open && (
        <div className="absolute z-20 mt-1 w-full overflow-hidden rounded-[var(--radius)] border bg-[var(--color-bg)] shadow-md">
          <div className="flex items-center gap-2 border-b px-3">
            <Search className="h-4 w-4 shrink-0 text-[var(--color-muted-fg)]" />
            <input
              ref={inputRef}
              value={search}
              onChange={(e) => onSearchChange(e.target.value)}
              onKeyDown={onKeyDown}
              placeholder="Search tool name…"
              className="h-10 w-full bg-transparent text-sm placeholder:text-[var(--color-muted-fg)] focus:outline-none"
            />
            {loading && <Spinner className="h-4 w-4 shrink-0" />}
          </div>
          <ul className="max-h-64 overflow-auto py-1">
            {tools.length === 0 ? (
              <li className="px-3 py-2 text-sm text-[var(--color-muted-fg)]">
                {loading ? "Searching…" : "No tools match your search"}
              </li>
            ) : (
              tools.map((t, i) => (
                <li key={t.id}>
                  <button
                    type="button"
                    onClick={() => choose(t)}
                    onMouseEnter={() => setActive(i)}
                    className={cn(
                      "flex w-full items-center gap-2 px-3 py-2 text-left text-sm",
                      i === active && "bg-[var(--color-muted)]",
                    )}
                  >
                    <Check className={cn("h-4 w-4 shrink-0", selected?.id === t.id ? "opacity-100" : "opacity-0")} />
                    <span className="text-[var(--color-muted-fg)]">{t.method}</span>
                    <span className="truncate">{t.name}</span>
                  </button>
                </li>
              ))
            )}
          </ul>
        </div>
      )}
    </div>
  );
}
