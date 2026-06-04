import type { Metadata } from "next";
import Link from "next/link";
import { ArrowRight, BookOpen, Boxes, KeyRound, Plug, Rocket, ShieldCheck, Users } from "lucide-react";
import { Card, CardContent } from "@/components/ui";
import { SiteHeader, SiteFooter } from "@/components/marketing";

export const metadata: Metadata = {
  title: "Documentation — MCPLoom",
  description: "Guides for installing, configuring, and using MCPLoom.",
};

const REPO_DOCS = "https://github.com/mcploom/mcploom/blob/main/docs";

const sections = [
  {
    icon: Rocket,
    title: "Getting started",
    links: [
      { label: "Getting started (try it)", href: `${REPO_DOCS}/getting-started.md` },
      { label: "Installation", href: `${REPO_DOCS}/installation.md` },
      { label: "Configuration", href: `${REPO_DOCS}/configuration.md` },
      { label: "Docker setup", href: `${REPO_DOCS}/docker.md` },
      { label: "Local development", href: `${REPO_DOCS}/local-development.md` },
    ],
  },
  {
    icon: Plug,
    title: "Building integrations",
    links: [
      { label: "Creating integrations", href: `${REPO_DOCS}/creating-integrations.md` },
      { label: "Authentication providers", href: `${REPO_DOCS}/authentication-providers.md` },
    ],
  },
  {
    icon: Boxes,
    title: "Using MCP",
    links: [
      { label: "MCP usage (Claude, Cursor, …)", href: `${REPO_DOCS}/mcp-usage.md` },
      { label: "Resources & prompts", href: `${REPO_DOCS}/resources-and-prompts.md` },
      { label: "Observability", href: `${REPO_DOCS}/observability.md` },
    ],
  },
  {
    icon: ShieldCheck,
    title: "Security",
    links: [
      { label: "Security model", href: `${REPO_DOCS}/security-model.md` },
    ],
  },
  {
    icon: Users,
    title: "Teams",
    links: [
      { label: "Team management & roles", href: `${REPO_DOCS}/team-management.md` },
    ],
  },
  {
    icon: BookOpen,
    title: "Architecture",
    links: [
      { label: "Architecture overview", href: `${REPO_DOCS}/architecture.md` },
    ],
  },
];

export default function DocsPage() {
  return (
    <div className="min-h-screen">
      <SiteHeader />

      <section className="mx-auto max-w-3xl px-6 py-16 text-center">
        <h1 className="text-4xl font-bold tracking-tight sm:text-5xl">Documentation</h1>
        <p className="mx-auto mt-4 max-w-xl text-lg text-[var(--color-muted-fg)]">
          Everything you need to install MCPLoom, connect a REST API, and use the
          hosted MCP endpoint from your agents.
        </p>
      </section>

      <section className="mx-auto max-w-5xl px-6 pb-12">
        <Card>
          <CardContent className="flex flex-col items-start gap-3 pt-6 sm:flex-row sm:items-center sm:justify-between">
            <div className="flex items-center gap-3">
              <KeyRound className="h-6 w-6 text-[var(--color-primary)]" />
              <div>
                <h2 className="font-semibold">Quickstart</h2>
                <p className="text-sm text-[var(--color-muted-fg)]">
                  Register → create a workspace → import an OpenAPI spec → configure auth → copy your MCP URL.
                </p>
              </div>
            </div>
            <Link href="/register" className="inline-flex items-center gap-1 text-sm font-medium text-[var(--color-primary)] hover:underline">
              Get started <ArrowRight className="h-4 w-4" />
            </Link>
          </CardContent>
        </Card>
      </section>

      <section className="mx-auto grid max-w-5xl gap-5 px-6 pb-20 sm:grid-cols-2 lg:grid-cols-3">
        {sections.map((s) => (
          <Card key={s.title}>
            <CardContent className="pt-6">
              <s.icon className="h-6 w-6 text-[var(--color-primary)]" />
              <h2 className="mt-3 font-semibold">{s.title}</h2>
              <ul className="mt-2 space-y-1.5 text-sm">
                {s.links.map((l) => (
                  <li key={l.href}>
                    <a href={l.href} className="text-[var(--color-muted-fg)] hover:text-[var(--color-primary)] hover:underline">
                      {l.label}
                    </a>
                  </li>
                ))}
              </ul>
            </CardContent>
          </Card>
        ))}
      </section>

      <SiteFooter />
    </div>
  );
}
