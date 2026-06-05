"use client";

import { useEffect, useState } from "react";
import { useParams, useRouter } from "next/navigation";
import Link from "next/link";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Trash2, RefreshCw, Link2, Unlink } from "lucide-react";
import { integrationApi, type SpecDiff } from "@/lib/api";
import { authTypes, authPlaceholder } from "@/lib/integration-auth";
import { useSession } from "@/lib/session";
import { isAbsoluteHttpUrl, parseJsonObject } from "@/lib/validation";
import { useToast, errMessage } from "@/components/toast";
import { Badge, Button, Card, CardContent, CardHeader, CardTitle, Input, Label, Spinner } from "@/components/ui";

function diffSummary(d: SpecDiff): string {
  return `${d.added.length} added, ${d.changed.length} changed, ${d.removed.length} removed (${d.unchanged} unchanged)`;
}

export default function EditIntegrationPage() {
  const { activeWorkspace } = useSession();
  const ws = activeWorkspace?.id;
  const id = String(useParams().id);
  const qc = useQueryClient();
  const router = useRouter();

  const q = useQuery({
    queryKey: ["integration", ws, id],
    queryFn: () => integrationApi.get(ws!, id),
    enabled: !!ws,
  });
  const integration = q.data?.integration;

  const invalidate = () => {
    qc.invalidateQueries({ queryKey: ["integration", ws, id] });
    qc.invalidateQueries({ queryKey: ["integrations", ws] });
  };

  if (!ws) return <p className="text-sm text-[var(--color-muted-fg)]">Select a workspace first.</p>;
  if (q.isLoading) return <Spinner className="h-6 w-6" />;
  if (q.isError || !integration) {
    return (
      <div className="space-y-4">
        <BackLink />
        <p className="text-sm text-[var(--color-danger)]">{errMessage(q.error, "Integration not found")}</p>
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <BackLink />
      <div className="flex items-center gap-3">
        <h1 className="text-2xl font-bold tracking-tight">{integration.name}</h1>
        <Badge tone="primary">{integration.source_type}</Badge>
      </div>

      <DetailsCard ws={ws} id={id} initialName={integration.name} initialBaseURL={integration.base_url} onSaved={invalidate} />
      <AuthCard ws={ws} id={id} currentType={q.data?.auth_type ?? "none"} onSaved={invalidate} />
      <SpecCard ws={ws} id={id} sourceType={integration.source_type} specURL={integration.spec_url} syncedAt={integration.spec_synced_at} onChanged={invalidate} />
      <DangerCard ws={ws} id={id} name={integration.name} onDeleted={() => router.push("/dashboard/integrations")} />
    </div>
  );
}

function BackLink() {
  return (
    <Link href="/dashboard/integrations" className="inline-flex items-center gap-1 text-sm text-[var(--color-muted-fg)] hover:text-[var(--color-fg)]">
      <ArrowLeft className="h-4 w-4" /> Integrations
    </Link>
  );
}

function DetailsCard({ ws, id, initialName, initialBaseURL, onSaved }: {
  ws: string; id: string; initialName: string; initialBaseURL: string; onSaved: () => void;
}) {
  const toast = useToast();
  const [name, setName] = useState(initialName);
  const [baseURL, setBaseURL] = useState(initialBaseURL);

  const save = useMutation({
    mutationFn: () => {
      const trimmedName = name.trim();
      const trimmedBaseURL = baseURL.trim();
      if (!trimmedName) throw new Error("Integration name is required");
      if (trimmedBaseURL && !isAbsoluteHttpUrl(trimmedBaseURL)) {
        throw new Error("Base URL must be an absolute http(s) URL");
      }
      return integrationApi.update(ws, id, { name: trimmedName, base_url: trimmedBaseURL });
    },
    onSuccess: () => { toast.success("Details saved"); onSaved(); },
    onError: (e) => toast.error(errMessage(e, "Could not save details")),
  });

  const dirty = name.trim() !== initialName || baseURL.trim() !== initialBaseURL;

  return (
    <Card>
      <CardHeader><CardTitle>Details</CardTitle></CardHeader>
      <CardContent className="space-y-4">
        <div className="space-y-1.5">
          <Label htmlFor="name">Name</Label>
          <Input id="name" value={name} onChange={(e) => setName(e.target.value)} placeholder="Acme API" />
        </div>
        <div className="space-y-1.5">
          <Label htmlFor="base_url">Base URL</Label>
          <Input id="base_url" value={baseURL} onChange={(e) => setBaseURL(e.target.value)} placeholder="https://api.acme.com" />
          <p className="text-xs text-[var(--color-muted-fg)]">The upstream API root that tool calls are sent to.</p>
        </div>
        <Button onClick={() => save.mutate()} disabled={save.isPending || !name.trim() || !dirty}>
          {save.isPending ? <Spinner /> : "Save details"}
        </Button>
      </CardContent>
    </Card>
  );
}

function AuthCard({ ws, id, currentType, onSaved }: {
  ws: string; id: string; currentType: string; onSaved: () => void;
}) {
  const toast = useToast();
  const [type, setType] = useState(currentType);
  const [config, setConfig] = useState("{\n  \n}");
  useEffect(() => setType(currentType), [currentType]);

  const isAuthCode = type === "oauth2_authorization_code";
  const status = useQuery({
    queryKey: ["oauth-status", ws, id],
    queryFn: () => integrationApi.oauthStatus(ws, id),
    enabled: isAuthCode && currentType === "oauth2_authorization_code",
  });

  const save = useMutation({
    mutationFn: () => {
      let parsed: unknown = {};
      if (type !== "none") {
        parsed = parseJsonObject(config, "Auth config");
      }
      return integrationApi.configureAuth(ws, id, { type, config: parsed });
    },
    onSuccess: () => { toast.success("Authentication updated"); onSaved(); },
    onError: (e) => toast.error(errMessage(e, "Could not update auth")),
  });

  const connect = useMutation({
    mutationFn: () => integrationApi.oauthAuthorize(ws, id, `${window.location.origin}/dashboard/integrations/${id}`),
    onSuccess: ({ authorization_url }) => { window.location.href = authorization_url; },
    onError: (e) => toast.error(errMessage(e, "Could not start authorization")),
  });
  const disconnect = useMutation({
    mutationFn: () => integrationApi.oauthDisconnect(ws, id),
    onSuccess: () => { toast.success("Disconnected"); status.refetch(); },
    onError: (e) => toast.error(errMessage(e, "Could not disconnect")),
  });

  return (
    <Card>
      <CardHeader><CardTitle>Authentication</CardTitle></CardHeader>
      <CardContent className="space-y-4">
        <p className="text-sm text-[var(--color-muted-fg)]">
          Current: <span className="font-medium text-[var(--color-fg)]">{currentType}</span>. Saving replaces the
          stored config (secrets are never shown back).
        </p>
        <div className="space-y-1.5">
          <Label>Auth type</Label>
          <select
            className="h-10 w-full rounded-[var(--radius)] border bg-transparent px-3 text-sm focus:outline-none focus:ring-2 focus:ring-[var(--color-primary)]"
            value={type}
            onChange={(e) => setType(e.target.value)}
          >
            {authTypes.map((a) => <option key={a.value} value={a.value}>{a.label}</option>)}
          </select>
        </div>
        {type !== "none" && (
          <div className="space-y-1.5">
            <Label>Config (JSON — stored encrypted)</Label>
            <textarea
              className="h-36 w-full rounded-[var(--radius)] border bg-transparent p-3 font-mono text-xs focus:outline-none focus:ring-2 focus:ring-[var(--color-primary)]"
              value={config}
              onChange={(e) => setConfig(e.target.value)}
              placeholder={authPlaceholder(type)}
            />
            <p className="text-xs text-[var(--color-muted-fg)]">{authPlaceholder(type)}</p>
          </div>
        )}
        <Button onClick={() => save.mutate()} disabled={save.isPending}>
          {save.isPending ? <Spinner /> : "Save authentication"}
        </Button>

        {isAuthCode && currentType === "oauth2_authorization_code" && (
          <div className="space-y-2 rounded-[var(--radius)] border p-3">
            <p className="text-sm font-medium">Your connected account</p>
            <p className="text-xs text-[var(--color-muted-fg)]">
              The per-user authorization-code grant needs you to connect your account so tool runs use your token.
            </p>
            <div className="flex items-center gap-3">
              <Badge tone={status.data?.connected ? "success" : "neutral"}>
                {status.isLoading ? "…" : status.data?.connected ? "Connected" : "Not connected"}
              </Badge>
              {status.data?.connected ? (
                <Button variant="outline" size="sm" disabled={disconnect.isPending} onClick={() => disconnect.mutate()}>
                  <Unlink className="h-4 w-4" /> Disconnect
                </Button>
              ) : (
                <Button size="sm" disabled={connect.isPending} onClick={() => connect.mutate()}>
                  <Link2 className="h-4 w-4" /> Connect account
                </Button>
              )}
            </div>
          </div>
        )}
      </CardContent>
    </Card>
  );
}

function SpecCard({ ws, id, sourceType, specURL, syncedAt, onChanged }: {
  ws: string; id: string; sourceType: string; specURL?: string; syncedAt?: string; onChanged: () => void;
}) {
  const toast = useToast();
  const [reimport, setReimport] = useState(false);
  const [mode, setMode] = useState<"paste" | "url">("paste");
  const [spec, setSpec] = useState("");
  const [url, setURL] = useState("");

  const resync = useMutation({
    mutationFn: async () => {
      const { diff, has_changes } = await integrationApi.specDiff(ws, id);
      if (!has_changes) { toast.success("Already up to date — no drift detected"); return; }
      if (!confirm(`Re-sync will apply: ${diffSummary(diff)}.\nTool curation is preserved. Continue?`)) return;
      const res = await integrationApi.specResync(ws, id);
      toast.success(`Re-synced: ${diffSummary(res.diff)}`);
    },
    onSuccess: onChanged,
    onError: (e) => toast.error(errMessage(e, "Could not re-sync")),
  });

  const doImport = useMutation({
    mutationFn: () => {
      if (mode === "url" && !isAbsoluteHttpUrl(url)) {
        throw new Error("Spec URL must be an absolute http(s) URL");
      }
      return integrationApi.import(ws, id, mode === "paste" ? { spec: spec.trim() } : { url: url.trim() });
    },
    onSuccess: (r) => {
      toast.success(`Imported — ${r.tools_generated} tools generated`);
      setReimport(false); setSpec(""); setURL("");
      onChanged();
    },
    onError: (e) => toast.error(errMessage(e, "Could not import spec")),
  });

  return (
    <Card>
      <CardHeader><CardTitle>Spec</CardTitle></CardHeader>
      <CardContent className="space-y-4 text-sm">
        <div className="flex flex-wrap gap-x-6 gap-y-1 text-[var(--color-muted-fg)]">
          <span>Source type: <span className="text-[var(--color-fg)]">{sourceType}</span></span>
          {specURL && <span>Source URL: <code className="text-xs">{specURL}</code></span>}
          {syncedAt && <span>Last synced: {new Date(syncedAt).toLocaleString()}</span>}
        </div>

        {specURL ? (
          <Button variant="outline" disabled={resync.isPending} onClick={() => resync.mutate()}>
            <RefreshCw className={resync.isPending ? "h-4 w-4 animate-spin" : "h-4 w-4"} /> Check for updates & re-sync
          </Button>
        ) : (
          <p className="text-xs text-[var(--color-muted-fg)]">
            This integration was imported inline (no source URL), so there&apos;s nothing to auto re-sync from. Re-import below to refresh tools.
          </p>
        )}

        <div className="border-t pt-3">
          {!reimport ? (
            <Button variant="ghost" size="sm" onClick={() => setReimport(true)}>Re-import spec…</Button>
          ) : (
            <div className="space-y-3">
              <p className="text-xs text-[var(--color-muted-fg)]">
                Re-import replaces the generated tools. Prefer <strong>re-sync</strong> when possible — it preserves
                per-tool curation; a plain re-import resets it.
              </p>
              <div className="flex gap-2">
                <Button size="sm" variant={mode === "paste" ? "primary" : "outline"} onClick={() => setMode("paste")}>Paste</Button>
                <Button size="sm" variant={mode === "url" ? "primary" : "outline"} onClick={() => setMode("url")}>URL</Button>
              </div>
              {mode === "paste" ? (
                <textarea
                  className="h-40 w-full rounded-[var(--radius)] border bg-transparent p-3 font-mono text-xs focus:outline-none focus:ring-2 focus:ring-[var(--color-primary)]"
                  placeholder="Paste OpenAPI/Swagger JSON or YAML (or GraphQL SDL)"
                  value={spec}
                  onChange={(e) => setSpec(e.target.value)}
                />
              ) : (
                <Input placeholder="https://api.acme.com/openapi.json" value={url} onChange={(e) => setURL(e.target.value)} />
              )}
              <div className="flex gap-2">
                <Button size="sm" disabled={doImport.isPending || (mode === "paste" ? !spec.trim() : !url.trim())} onClick={() => doImport.mutate()}>
                  {doImport.isPending ? <Spinner /> : "Import"}
                </Button>
                <Button size="sm" variant="ghost" onClick={() => setReimport(false)}>Cancel</Button>
              </div>
            </div>
          )}
        </div>
      </CardContent>
    </Card>
  );
}

function DangerCard({ ws, id, name, onDeleted }: {
  ws: string; id: string; name: string; onDeleted: () => void;
}) {
  const toast = useToast();
  const del = useMutation({
    mutationFn: () => integrationApi.remove(ws, id),
    onSuccess: () => { toast.success("Integration deleted"); onDeleted(); },
    onError: (e) => toast.error(errMessage(e, "Could not delete integration")),
  });
  return (
    <Card className="border-[var(--color-danger)]/40">
      <CardHeader><CardTitle>Danger zone</CardTitle></CardHeader>
      <CardContent className="flex items-center justify-between gap-4">
        <p className="text-sm text-[var(--color-muted-fg)]">
          Deleting removes this integration and all of its generated tools. This cannot be undone.
        </p>
        <Button
          variant="danger"
          disabled={del.isPending}
          onClick={() => { if (confirm(`Delete "${name}" and all of its tools?`)) del.mutate(); }}
        >
          <Trash2 className="h-4 w-4" /> Delete
        </Button>
      </CardContent>
    </Card>
  );
}
