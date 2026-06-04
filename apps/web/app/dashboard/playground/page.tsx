"use client";

import { useInfiniteQuery } from "@tanstack/react-query";
import { useState, useMemo } from "react";
import { toolApi, type RunResult, type Tool } from "@/lib/api";
import { useSession } from "@/lib/session";
import { Badge, Button, Card, CardContent, CardHeader, CardTitle, Spinner } from "@/components/ui";
import { SchemaForm, hasObjectProperties } from "@/components/schema-form";
import { cn } from "@/lib/utils";

const PLAYGROUND_PAGE_SIZE = 100;

export default function PlaygroundPage() {
  const { activeWorkspace } = useSession();
  const ws = activeWorkspace?.id;

  const { data, isLoading, fetchNextPage, hasNextPage, isFetchingNextPage } = useInfiniteQuery({
    queryKey: ["tools", ws, "playground"],
    queryFn: ({ pageParam }) => toolApi.list(ws!, { limit: PLAYGROUND_PAGE_SIZE, offset: pageParam }),
    initialPageParam: 0,
    getNextPageParam: (last, pages) =>
      last.tools.length === PLAYGROUND_PAGE_SIZE ? pages.length * PLAYGROUND_PAGE_SIZE : undefined,
    enabled: !!ws,
  });

  const allTools = useMemo(() => data?.pages.flatMap((p) => p.tools) ?? [], [data]);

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
        if (args.trim()) {
          try { parsed = JSON.parse(args); } catch { throw new Error("Arguments are not valid JSON"); }
        }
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

      {isLoading ? <Spinner /> : (
        <div className="grid gap-6 lg:grid-cols-2">
          <Card>
            <CardHeader><CardTitle>Request</CardTitle></CardHeader>
            <CardContent className="space-y-4">
              <select
                className="h-10 w-full rounded-[var(--radius)] border bg-transparent px-3 text-sm focus:outline-none focus:ring-2 focus:ring-[var(--color-primary)]"
                value={selected?.id ?? ""}
                onChange={(e) => selectTool(allTools.find((x) => x.id === e.target.value) ?? null)}
              >
                <option value="">Select a tool…</option>
                {allTools.map((t) => (
                  <option key={t.id} value={t.id}>{t.method} · {t.name}</option>
                ))}
              </select>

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
      )}
    </div>
  );
}
