import type { Metadata } from "next";
import Link from "next/link";
import { Check } from "lucide-react";
import { Button, Card, CardContent } from "@/components/ui";
import { SiteHeader, SiteFooter } from "@/components/marketing";

export const metadata: Metadata = {
  title: "Pricing — MCPLoom",
  description: "MCPLoom is open source and free to self-host. A managed edition is coming soon.",
};

const tiers = [
  {
    name: "Self-hosted",
    price: "Free",
    blurb: "MIT licensed. Run it anywhere with Docker.",
    cta: { label: "Deploy yourself", href: "https://github.com/mcploom/mcploom" },
    highlight: false,
    features: [
      "Unlimited workspaces, integrations & tools",
      "Hosted multi-tenant MCP endpoint",
      "All 5 auth providers + AES-256 secret encryption",
      "Per-endpoint API keys, rate limiting, SSRF guard",
      "Team roles (owner / admin / member)",
      "Analytics & audit log",
    ],
  },
  {
    name: "Managed",
    price: "Coming soon",
    blurb: "Hosted, scaled, and backed up for you.",
    cta: { label: "Join the waitlist", href: "/register" },
    highlight: true,
    features: [
      "Everything in self-hosted",
      "Zero-ops hosting with autoscaling",
      "Managed Postgres & Redis with backups",
      "Transactional email for invites",
      "SSO & usage analytics",
      "Priority support",
    ],
  },
];

const faqs = [
  {
    q: "Is MCPLoom really free?",
    a: "Yes. The self-hosted edition is MIT licensed — there are no feature flags or seat limits. You only pay for the infrastructure you run it on.",
  },
  {
    q: "What do I need to self-host?",
    a: "Docker. The compose stack bundles the API, frontend, Postgres, and Redis. See the installation docs to get running in minutes.",
  },
  {
    q: "When is the managed edition available?",
    a: "It's in development. Create an account to be notified — your self-hosted data and config concepts carry over.",
  },
];

export default function PricingPage() {
  return (
    <div className="min-h-screen">
      <SiteHeader />

      <section className="mx-auto max-w-3xl px-6 py-16 text-center">
        <h1 className="text-4xl font-bold tracking-tight sm:text-5xl">Simple, open pricing</h1>
        <p className="mx-auto mt-4 max-w-xl text-lg text-[var(--color-muted-fg)]">
          The platform is open source. Self-host for free, or let us run it for you.
        </p>
      </section>

      <section className="mx-auto grid max-w-4xl gap-6 px-6 pb-16 sm:grid-cols-2">
        {tiers.map((t) => (
          <Card key={t.name} className={t.highlight ? "ring-2 ring-[var(--color-primary)]" : ""}>
            <CardContent className="flex h-full flex-col pt-6">
              <h2 className="font-semibold">{t.name}</h2>
              <p className="mt-1 text-3xl font-bold">{t.price}</p>
              <p className="mt-1 text-sm text-[var(--color-muted-fg)]">{t.blurb}</p>
              <ul className="mt-5 flex-1 space-y-2 text-sm">
                {t.features.map((f) => (
                  <li key={f} className="flex items-start gap-2">
                    <Check className="mt-0.5 h-4 w-4 shrink-0 text-[var(--color-success)]" />
                    <span>{f}</span>
                  </li>
                ))}
              </ul>
              <Link href={t.cta.href} className="mt-6 block">
                <Button variant={t.highlight ? "primary" : "outline"} className="w-full">
                  {t.cta.label}
                </Button>
              </Link>
            </CardContent>
          </Card>
        ))}
      </section>

      <section className="mx-auto max-w-3xl px-6 pb-20">
        <h2 className="text-center text-2xl font-bold tracking-tight">Frequently asked</h2>
        <dl className="mt-8 space-y-6">
          {faqs.map((f) => (
            <div key={f.q}>
              <dt className="font-medium">{f.q}</dt>
              <dd className="mt-1 text-sm text-[var(--color-muted-fg)]">{f.a}</dd>
            </div>
          ))}
        </dl>
      </section>

      <SiteFooter />
    </div>
  );
}
