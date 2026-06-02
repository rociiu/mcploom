"use client";

import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { toolApi, type RunResult, type Tool } from "@/lib/api";
import { useSession } from "@/lib/session";
import { Badge, Button, Card, CardContent, CardHeader, CardTitle, Spinner } from "@/components/ui";

export default function PlaygroundPage() {
  const { activeWorkspace } = useSession();
  const ws = activeWorkspace?.id;

  const { data, isLoading } = useQuery({
    queryKey: ["tools", ws],
    queryFn: () => toolApi.list(ws!),
    enabled: !!ws,
  });

  const [selected, setSelected] = useState<Tool | null>(null);
  const [args, setArgs] = useState("{\n  \n}");
  const [running, setRunning] = useState(false);
  const [result, setResult] = useState<RunResult | null>(null);
  const [error, setError] = useState<string | null>(null);

  if (!ws) return <p className="text-sm text-[var(--color-muted-fg)]">Select a workspace first.</p>;

  async function run() {
    if (!selected) return;
    setRunning(true); setError(null); setResult(null);
    try {
      let parsed: Record<string, unknown> = {};
      if (args.trim()) {
        try { parsed = JSON.parse(args); } catch { throw new Error("Arguments are not valid JSON"); }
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
                onChange={(e) => {
                  const t = data?.tools.find((x) => x.id === e.target.value) ?? null;
                  setSelected(t); setResult(null); setError(null);
                }}
              >
                <option value="">Select a tool…</option>
                {data?.tools.map((t) => (
                  <option key={t.id} value={t.id}>{t.method} · {t.name}</option>
                ))}
              </select>

              {selected && (
                <>
                  <div>
                    <p className="mb-1 text-xs font-medium text-[var(--color-muted-fg)]">Input schema</p>
                    <pre className="max-h-40 overflow-auto rounded-[var(--radius)] border bg-[var(--color-muted)] p-3 text-xs">
                      {JSON.stringify(selected.input_schema, null, 2)}
                    </pre>
                  </div>
                  <div>
                    <p className="mb-1 text-xs font-medium text-[var(--color-muted-fg)]">Arguments (JSON)</p>
                    <textarea
                      className="h-40 w-full rounded-[var(--radius)] border bg-transparent p-3 font-mono text-xs focus:outline-none focus:ring-2 focus:ring-[var(--color-primary)]"
                      value={args}
                      onChange={(e) => setArgs(e.target.value)}
                    />
                  </div>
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
