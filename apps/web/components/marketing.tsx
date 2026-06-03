import Link from "next/link";
import { Button } from "./ui";
import { ThemeToggle } from "./theme-toggle";

const GITHUB_URL = "https://github.com/mcploom/mcploom";

// SiteHeader is the shared marketing navigation. `homeAnchors` switches the
// Features/Pricing links between same-page anchors (on the landing page) and
// routes (on other marketing pages).
export function SiteHeader({ homeAnchors = false }: { homeAnchors?: boolean }) {
  const featuresHref = homeAnchors ? "#features" : "/#features";
  return (
    <header className="mx-auto flex max-w-6xl items-center justify-between px-6 py-5">
      <Link href="/" className="flex items-center gap-2 font-semibold">
        <span className="grid h-8 w-8 place-items-center rounded-lg bg-[var(--color-primary)] text-[var(--color-primary-fg)]">M</span>
        MCPLoom
      </Link>
      <nav className="flex items-center gap-1 text-sm">
        <a className="px-3 py-2 text-[var(--color-muted-fg)] hover:text-[var(--color-fg)]" href={featuresHref}>Features</a>
        <Link className="px-3 py-2 text-[var(--color-muted-fg)] hover:text-[var(--color-fg)]" href="/pricing">Pricing</Link>
        <Link className="px-3 py-2 text-[var(--color-muted-fg)] hover:text-[var(--color-fg)]" href="/docs">Docs</Link>
        <a className="px-3 py-2 text-[var(--color-muted-fg)] hover:text-[var(--color-fg)]" href={GITHUB_URL}>GitHub</a>
        <ThemeToggle />
        <Link href="/login"><Button variant="ghost" size="sm">Sign in</Button></Link>
        <Link href="/register"><Button size="sm">Get started</Button></Link>
      </nav>
    </header>
  );
}

// SiteFooter is the shared marketing footer.
export function SiteFooter() {
  return (
    <footer className="border-t">
      <div className="mx-auto flex max-w-6xl flex-col items-center justify-between gap-2 px-6 py-8 text-sm text-[var(--color-muted-fg)] sm:flex-row">
        <span>© {new Date().getFullYear()} MCPLoom</span>
        <nav className="flex items-center gap-4">
          <Link href="/pricing" className="hover:text-[var(--color-fg)]">Pricing</Link>
          <Link href="/docs" className="hover:text-[var(--color-fg)]">Docs</Link>
          <a href={GITHUB_URL} className="hover:text-[var(--color-fg)]">GitHub</a>
        </nav>
        <span>MIT licensed · Built with Next.js &amp; Go</span>
      </div>
    </footer>
  );
}
