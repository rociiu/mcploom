"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { Check } from "lucide-react";
import { integrationApi, type Integration } from "@/lib/api";
import { useSession } from "@/lib/session";
import {
  Badge, Button, Card, CardContent, CardHeader, CardTitle, Input, Label, Spinner,
} from "@/components/ui";
import { cn } from "@/lib/utils";

const steps = ["Create", "Import spec", "Configure auth", "Publish"];

const authTypes = [
  { value: "none", label: "None" },
  { value: "api_key", label: "API key" },
  { value: "bearer", label: "Bearer token" },
  { value: "basic", label: "Basic auth" },
  { value: "oauth2_client_credentials", label: "OAuth2 client credentials" },
  { value: "oauth2_authorization_code", label: "OAuth2 authorization code (per-user)" },
  { value: "custom_header", label: "Custom headers" },
];

export default function NewIntegrationWizard() {
  const { activeWorkspace } = useSession();
  const router = useRouter();
  const ws = activeWorkspace?.id;

  const [step, setStep] = useState(0);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [name, setName] = useState("");
  const [baseURL, setBaseURL] = useState("");
  const [sourceType, setSourceType] = useState<"rest" | "graphql">("rest");
  const [integration, setIntegration] = useState<Integration | null>(null);
  const isGraphQL = sourceType === "graphql";

  const [specMode, setSpecMode] = useState<"paste" | "url">("paste");
  const [spec, setSpec] = useState("");
  const [specURL, setSpecURL] = useState("");
  const [importResult, setImportResult] = useState<{ tools_generated: number; tool_names: string[] } | null>(null);

  const [authType, setAuthType] = useState("none");
  const [authConfig, setAuthConfig] = useState('{\n  \n}');

  if (!ws) return <p className="text-sm text-[var(--color-muted-fg)]">Select a workspace first.</p>;

  async function createIntegration() {
    setBusy(true); setError(null);
    try {
      const { integration } = await integrationApi.create(ws!, { name, base_url: baseURL, source_type: sourceType });
      setIntegration(integration);
      setStep(1);
    } catch (e) { setError(msg(e)); } finally { setBusy(false); }
  }

  async function importSpec() {
    if (!integration) return;
    setBusy(true); setError(null);
    try {
      const body = specMode === "paste" ? { spec } : { url: specURL };
      const res = await integrationApi.import(ws!, integration.id, body);
      setImportResult(res);
      setStep(2);
    } catch (e) { setError(msg(e)); } finally { setBusy(false); }
  }

  async function configureAuth() {
    if (!integration) return;
    setBusy(true); setError(null);
    try {
      let config: unknown = {};
      if (authType !== "none") {
        try { config = JSON.parse(authConfig); }
        catch { throw new Error("Auth config is not valid JSON"); }
      }
      await integrationApi.configureAuth(ws!, integration.id, { type: authType, config });
      setStep(3);
    } catch (e) { setError(msg(e)); } finally { setBusy(false); }
  }

  // Per-user authorization-code grant: redirect the user to the IdP to connect
  // their account. On return, the callback stores their token server-side.
  async function connectAccount() {
    if (!integration) return;
    setBusy(true); setError(null);
    try {
      const { authorization_url } = await integrationApi.oauthAuthorize(
        ws!, integration.id, `${window.location.origin}/dashboard/tools`);
      window.location.href = authorization_url;
    } catch (e) { setError(msg(e)); setBusy(false); }
  }

  return (
    <div className="space-y-6">
      <h1 className="text-2xl font-bold tracking-tight">New integration</h1>

      <ol className="flex items-center gap-2 text-sm">
        {steps.map((s, i) => (
          <li key={s} className="flex items-center gap-2">
            <span className={cn(
              "grid h-6 w-6 place-items-center rounded-full text-xs",
              i < step ? "bg-[var(--color-success)] text-white"
                : i === step ? "bg-[var(--color-primary)] text-[var(--color-primary-fg)]"
                : "bg-[var(--color-muted)] text-[var(--color-muted-fg)]",
            )}>
              {i < step ? <Check className="h-3 w-3" /> : i + 1}
            </span>
            <span className={cn(i === step ? "font-medium" : "text-[var(--color-muted-fg)]")}>{s}</span>
            {i < steps.length - 1 && <span className="mx-1 text-[var(--color-border)]">/</span>}
          </li>
        ))}
      </ol>

      {error && <p className="text-sm text-[var(--color-danger)]">{error}</p>}

      {step === 0 && (
        <Card><CardHeader><CardTitle>Create integration</CardTitle></CardHeader>
          <CardContent className="space-y-4">
            <div className="space-y-1.5">
              <Label>Name</Label>
              <Input placeholder="Acme API" value={name} onChange={(e) => setName(e.target.value)} />
            </div>
            <div className="space-y-1.5">
              <Label>Source type</Label>
              <select
                className="h-10 w-full rounded-[var(--radius)] border bg-transparent px-3 text-sm focus:outline-none focus:ring-2 focus:ring-[var(--color-primary)]"
                value={sourceType}
                onChange={(e) => setSourceType(e.target.value as "rest" | "graphql")}
              >
                <option value="rest">REST (OpenAPI / Swagger)</option>
                <option value="graphql">GraphQL (SDL)</option>
              </select>
            </div>
            <div className="space-y-1.5">
              <Label>
                Base URL{isGraphQL ? " (the GraphQL endpoint)" : " (optional — inferred from spec if omitted)"}
              </Label>
              <Input
                placeholder={isGraphQL ? "https://api.acme.com/graphql" : "https://api.acme.com"}
                value={baseURL}
                onChange={(e) => setBaseURL(e.target.value)}
              />
            </div>
            <Button onClick={createIntegration} disabled={busy || !name.trim()}>
              {busy ? <Spinner /> : "Continue"}
            </Button>
          </CardContent>
        </Card>
      )}

      {step === 1 && (
        <Card><CardHeader><CardTitle>{isGraphQL ? "Import GraphQL schema (SDL)" : "Import OpenAPI / Swagger"}</CardTitle></CardHeader>
          <CardContent className="space-y-4">
            <div className="flex gap-2">
              <Button size="sm" variant={specMode === "paste" ? "primary" : "outline"} onClick={() => setSpecMode("paste")}>Paste</Button>
              <Button size="sm" variant={specMode === "url" ? "primary" : "outline"} onClick={() => setSpecMode("url")}>From URL</Button>
            </div>
            {specMode === "paste" ? (
              <textarea
                className="h-64 w-full rounded-[var(--radius)] border bg-transparent p-3 font-mono text-xs focus:outline-none focus:ring-2 focus:ring-[var(--color-primary)]"
                placeholder={isGraphQL ? "Paste your GraphQL SDL (type Query { … })…" : "Paste your OpenAPI 3.x or Swagger 2.0 document (JSON or YAML)…"}
                value={spec}
                onChange={(e) => setSpec(e.target.value)}
              />
            ) : (
              <Input placeholder={isGraphQL ? "https://api.acme.com/schema.graphql" : "https://api.acme.com/openapi.json"} value={specURL} onChange={(e) => setSpecURL(e.target.value)} />
            )}
            <Button onClick={importSpec} disabled={busy || (specMode === "paste" ? !spec.trim() : !specURL.trim())}>
              {busy ? <Spinner /> : "Parse & generate tools"}
            </Button>
          </CardContent>
        </Card>
      )}

      {step === 2 && (
        <Card><CardHeader><CardTitle>Configure authentication</CardTitle></CardHeader>
          <CardContent className="space-y-4">
            {importResult && (
              <div className="flex flex-wrap items-center gap-2 rounded-[var(--radius)] border bg-[var(--color-muted)] p-3 text-sm">
                <Badge tone="success">{importResult.tools_generated} tools generated</Badge>
                {importResult.tool_names.slice(0, 8).map((n) => <code key={n} className="text-xs">{n}</code>)}
              </div>
            )}
            <div className="space-y-1.5">
              <Label>Auth type</Label>
              <select
                className="h-10 w-full rounded-[var(--radius)] border bg-transparent px-3 text-sm focus:outline-none focus:ring-2 focus:ring-[var(--color-primary)]"
                value={authType}
                onChange={(e) => setAuthType(e.target.value)}
              >
                {authTypes.map((a) => <option key={a.value} value={a.value}>{a.label}</option>)}
              </select>
            </div>
            {authType !== "none" && (
              <div className="space-y-1.5">
                <Label>Config (JSON — stored encrypted)</Label>
                <textarea
                  className="h-40 w-full rounded-[var(--radius)] border bg-transparent p-3 font-mono text-xs focus:outline-none focus:ring-2 focus:ring-[var(--color-primary)]"
                  value={authConfig}
                  onChange={(e) => setAuthConfig(e.target.value)}
                  placeholder={authPlaceholder(authType)}
                />
                <p className="text-xs text-[var(--color-muted-fg)]">{authPlaceholder(authType)}</p>
              </div>
            )}
            <Button onClick={configureAuth} disabled={busy}>{busy ? <Spinner /> : "Save & publish"}</Button>
          </CardContent>
        </Card>
      )}

      {step === 3 && (
        <Card><CardHeader><CardTitle>Published 🎉</CardTitle></CardHeader>
          <CardContent className="space-y-4">
            <p className="text-sm text-[var(--color-muted-fg)]">
              Your tools are live on the workspace MCP endpoint. Manage them under Tools, or
              try them in the Playground.
            </p>
            {authType === "oauth2_authorization_code" && (
              <div className="space-y-2 rounded-[var(--radius)] border border-[var(--color-border)] p-3">
                <p className="text-sm font-medium">Connect your account</p>
                <p className="text-xs text-[var(--color-muted-fg)]">
                  This integration uses the per-user authorization-code grant. Connect your
                  account so your tool runs use your access token. (The unauthenticated MCP
                  endpoint can&apos;t use this auth type.)
                </p>
                <Button onClick={connectAccount} disabled={busy}>
                  {busy ? <Spinner /> : "Connect account"}
                </Button>
              </div>
            )}
            <div className="flex gap-3">
              <Button onClick={() => router.push("/dashboard/tools")}>Go to Tools</Button>
              <Button variant="outline" onClick={() => router.push("/dashboard")}>Back to overview</Button>
            </div>
          </CardContent>
        </Card>
      )}
    </div>
  );
}

function authPlaceholder(type: string): string {
  switch (type) {
    case "api_key": return '{ "key": "X-API-Key", "value": "…", "in": "header" }';
    case "bearer": return '{ "token": "…" }';
    case "basic": return '{ "username": "…", "password": "…" }';
    case "oauth2_client_credentials": return '{ "token_url": "…", "client_id": "…", "client_secret": "…", "scopes": [] }';
    case "oauth2_authorization_code": return '{ "auth_url": "…", "token_url": "…", "client_id": "…", "client_secret": "…", "redirect_uri": "https://YOUR_HOST/oauth/callback", "scopes": [], "pkce": true }';
    case "custom_header": return '{ "headers": { "X-Org": "acme" } }';
    default: return "{}";
  }
}

function msg(e: unknown) { return e instanceof Error ? e.message : "Something went wrong"; }
