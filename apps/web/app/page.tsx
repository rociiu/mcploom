import Link from "next/link";
import { ArrowRight, Boxes, KeyRound, Plug, ShieldCheck, Activity, Zap } from "lucide-react";
import { Button, Card, CardContent } from "@/components/ui";
import { SiteHeader, SiteFooter } from "@/components/marketing";

const features = [
  { icon: Plug, title: "OpenAPI import", body: "OpenAPI 3.x and Swagger 2.0 via file, paste, or URL." },
  { icon: Zap, title: "Auto tool generation", body: "GET /users becomes get_users with full schemas." },
  { icon: Boxes, title: "Dynamic MCP runtime", body: "One multi-tenant runtime. No servers to deploy." },
  { icon: KeyRound, title: "6 auth strategies", body: "API key, Bearer, Basic, OAuth2 (service + per-user), custom headers." },
  { icon: ShieldCheck, title: "Encrypted at rest", body: "AES-256-GCM. Secrets never reach the browser." },
  { icon: Activity, title: "Built-in analytics", body: "Requests, success rate, latency, top tools." },
];

export default function Home() {
  return (
    <div className="min-h-screen">
      <SiteHeader homeAnchors />

      <section className="bg-grid">
        <div className="mx-auto max-w-3xl px-6 py-24 text-center">
          <span className="inline-flex items-center gap-2 rounded-full border px-3 py-1 text-xs text-[var(--color-muted-fg)]">
            Open source · Self-hosted · MIT licensed
          </span>
          <h1 className="mt-6 text-balance text-5xl font-bold tracking-tight sm:text-6xl">
            Turn any REST API into an MCP server you host
          </h1>
          <p className="mx-auto mt-6 max-w-xl text-lg text-[var(--color-muted-fg)]">
            Upload an OpenAPI spec, configure auth, and get an MCP endpoint your AI
            agents can call. No code, and one service hosts every API&apos;s endpoint.
            Run it entirely on your own infrastructure.
          </p>
          <div className="mt-8 flex items-center justify-center gap-3">
            <a href="https://github.com/mcploom/mcploom"><Button size="lg">Deploy with Docker <ArrowRight className="h-4 w-4" /></Button></a>
            <Link href="/docs"><Button size="lg" variant="outline">Read the docs</Button></Link>
          </div>

          <div className="mx-auto mt-14 max-w-lg rounded-[var(--radius)] border bg-[var(--color-card)] p-4 text-left font-mono text-sm shadow-sm">
            <div className="text-[var(--color-muted-fg)]">REST API → MCPLoom → Hosted MCP</div>
            <div className="mt-2 text-[var(--color-primary)]">https://mcploom.example.com/mcp/acme-inc-ab12-7f5c9a2b</div>
            <div className="mt-1 text-[var(--color-muted-fg)]">→ Claude · Cursor · Codex · Agents</div>
          </div>
        </div>
      </section>

      <section id="features" className="mx-auto max-w-6xl px-6 py-20">
        <h2 className="text-center text-3xl font-bold tracking-tight">Everything you need to ship MCP</h2>
        <div className="mt-12 grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
          {features.map((f) => (
            <Card key={f.title}>
              <CardContent className="pt-6">
                <f.icon className="h-6 w-6 text-[var(--color-primary)]" />
                <h3 className="mt-4 font-semibold">{f.title}</h3>
                <p className="mt-1 text-sm text-[var(--color-muted-fg)]">{f.body}</p>
              </CardContent>
            </Card>
          ))}
        </div>
      </section>

      <section id="self-host" className="mx-auto max-w-3xl px-6 py-20 text-center">
        <h2 className="text-3xl font-bold tracking-tight">Free and fully self-hosted</h2>
        <p className="mx-auto mt-4 max-w-xl text-[var(--color-muted-fg)]">
          The entire platform is MIT licensed — no paid tiers, no feature flags, no
          managed lock-in. Run it on your own infrastructure with one Docker Compose
          command, and your data never leaves your servers.
        </p>
        <div className="mt-8 flex items-center justify-center gap-3">
          <a href="https://github.com/mcploom/mcploom"><Button size="lg">Get the source <ArrowRight className="h-4 w-4" /></Button></a>
          <Link href="/docs"><Button size="lg" variant="outline">Installation guide</Button></Link>
        </div>
      </section>

      <SiteFooter />
    </div>
  );
}
