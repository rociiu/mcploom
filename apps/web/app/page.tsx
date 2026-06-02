import Link from "next/link";
import { ArrowRight, Boxes, KeyRound, Plug, ShieldCheck, Activity, Zap } from "lucide-react";
import { Button, Card, CardContent } from "@/components/ui";
import { ThemeToggle } from "@/components/theme-toggle";

const features = [
  { icon: Plug, title: "OpenAPI import", body: "OpenAPI 3.x and Swagger 2.0 via file, paste, or URL." },
  { icon: Zap, title: "Auto tool generation", body: "GET /users becomes get_users with full schemas." },
  { icon: Boxes, title: "Dynamic MCP runtime", body: "One multi-tenant runtime. No servers to deploy." },
  { icon: KeyRound, title: "5 auth strategies", body: "API key, Bearer, Basic, OAuth2, custom headers." },
  { icon: ShieldCheck, title: "Encrypted at rest", body: "AES-256-GCM. Secrets never reach the browser." },
  { icon: Activity, title: "Built-in analytics", body: "Requests, success rate, latency, top tools." },
];

export default function Home() {
  return (
    <div className="min-h-screen">
      <header className="mx-auto flex max-w-6xl items-center justify-between px-6 py-5">
        <Link href="/" className="flex items-center gap-2 font-semibold">
          <span className="grid h-8 w-8 place-items-center rounded-lg bg-[var(--color-primary)] text-[var(--color-primary-fg)]">C</span>
          Conduit
        </Link>
        <nav className="flex items-center gap-1 text-sm">
          <a className="px-3 py-2 text-[var(--color-muted-fg)] hover:text-[var(--color-fg)]" href="#features">Features</a>
          <a className="px-3 py-2 text-[var(--color-muted-fg)] hover:text-[var(--color-fg)]" href="#pricing">Pricing</a>
          <a className="px-3 py-2 text-[var(--color-muted-fg)] hover:text-[var(--color-fg)]" href="https://github.com/conduithq/conduit">GitHub</a>
          <ThemeToggle />
          <Link href="/login"><Button variant="ghost" size="sm">Sign in</Button></Link>
          <Link href="/register"><Button size="sm">Get started</Button></Link>
        </nav>
      </header>

      <section className="bg-grid">
        <div className="mx-auto max-w-3xl px-6 py-24 text-center">
          <span className="inline-flex items-center gap-2 rounded-full border px-3 py-1 text-xs text-[var(--color-muted-fg)]">
            Open source · MIT licensed
          </span>
          <h1 className="mt-6 text-balance text-5xl font-bold tracking-tight sm:text-6xl">
            Turn any REST API into a hosted MCP server
          </h1>
          <p className="mx-auto mt-6 max-w-xl text-lg text-[var(--color-muted-fg)]">
            Upload an OpenAPI spec, configure auth, and instantly get an MCP endpoint
            your AI agents can call. No code. No server to run.
          </p>
          <div className="mt-8 flex items-center justify-center gap-3">
            <Link href="/register"><Button size="lg">Start free <ArrowRight className="h-4 w-4" /></Button></Link>
            <a href="https://github.com/conduithq/conduit"><Button size="lg" variant="outline">Star on GitHub</Button></a>
          </div>

          <div className="mx-auto mt-14 max-w-lg rounded-[var(--radius)] border bg-[var(--color-card)] p-4 text-left font-mono text-sm shadow-sm">
            <div className="text-[var(--color-muted-fg)]">REST API → Conduit → Hosted MCP</div>
            <div className="mt-2 text-[var(--color-primary)]">https://conduit.example.com/mcp/acme-inc</div>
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

      <section id="pricing" className="mx-auto max-w-6xl px-6 py-20">
        <h2 className="text-center text-3xl font-bold tracking-tight">Simple, open pricing</h2>
        <div className="mx-auto mt-12 grid max-w-3xl gap-5 sm:grid-cols-2">
          <Card>
            <CardContent className="pt-6">
              <h3 className="font-semibold">Self-hosted</h3>
              <p className="mt-1 text-3xl font-bold">Free</p>
              <p className="mt-1 text-sm text-[var(--color-muted-fg)]">MIT licensed. Run it anywhere with Docker.</p>
              <Link href="https://github.com/conduithq/conduit" className="mt-4 block">
                <Button variant="outline" className="w-full">Deploy yourself</Button>
              </Link>
            </CardContent>
          </Card>
          <Card>
            <CardContent className="pt-6">
              <h3 className="font-semibold">Managed</h3>
              <p className="mt-1 text-3xl font-bold">Coming soon</p>
              <p className="mt-1 text-sm text-[var(--color-muted-fg)]">Hosted, scaled, and backed up for you.</p>
              <Link href="/register" className="mt-4 block">
                <Button className="w-full">Join the waitlist</Button>
              </Link>
            </CardContent>
          </Card>
        </div>
      </section>

      <footer className="border-t">
        <div className="mx-auto flex max-w-6xl items-center justify-between px-6 py-8 text-sm text-[var(--color-muted-fg)]">
          <span>© {new Date().getFullYear()} Conduit</span>
          <span>MIT licensed · Built with Next.js & Go</span>
        </div>
      </footer>
    </div>
  );
}
