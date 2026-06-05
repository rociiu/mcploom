"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { BarChart3, LayoutDashboard, Plug, Wrench, FlaskConical, Settings, LogOut, Menu } from "lucide-react";
import { useSession } from "@/lib/session";
import { Button, Spinner } from "@/components/ui";
import { WorkspaceSwitcher, FirstWorkspaceOnboarding } from "@/components/workspace-switcher";
import { ThemeToggle } from "@/components/theme-toggle";
import { cn } from "@/lib/utils";

const nav = [
  { href: "/dashboard", label: "Overview", icon: LayoutDashboard, exact: true },
  { href: "/dashboard/analytics", label: "Analytics", icon: BarChart3 },
  { href: "/dashboard/integrations", label: "Integrations", icon: Plug },
  { href: "/dashboard/tools", label: "Tools", icon: Wrench },
  { href: "/dashboard/playground", label: "Playground", icon: FlaskConical },
  { href: "/dashboard/settings", label: "Settings", icon: Settings },
];

export default function DashboardLayout({ children }: { children: React.ReactNode }) {
  const { user, workspaces, loading, logout } = useSession();
  const router = useRouter();
  const pathname = usePathname();
  const [mobileOpen, setMobileOpen] = useState(false);

  useEffect(() => {
    if (!loading && !user) router.replace("/login");
  }, [loading, user, router]);

  // Close the mobile drawer on navigation.
  useEffect(() => setMobileOpen(false), [pathname]);

  if (loading || !user) {
    return <div className="grid min-h-screen place-items-center"><Spinner className="h-6 w-6" /></div>;
  }

  // First-run: no workspace yet → show a clear, full-screen onboarding instead
  // of the dashboard chrome with an easy-to-miss sidebar form.
  if (workspaces.length === 0) {
    return <FirstWorkspaceOnboarding />;
  }

  return (
    <div className="flex min-h-screen">
      {mobileOpen && (
        <div
          className="fixed inset-0 z-30 bg-black/40 md:hidden"
          aria-hidden
          onClick={() => setMobileOpen(false)}
        />
      )}
      <aside
        className={cn(
          "fixed inset-y-0 left-0 z-40 flex w-60 shrink-0 flex-col border-r bg-[var(--color-bg)] p-4 transition-transform md:static md:translate-x-0",
          mobileOpen ? "translate-x-0" : "-translate-x-full",
        )}
      >
        <Link href="/dashboard" className="mb-6 flex items-center gap-2 px-2 font-semibold">
          <span className="grid h-7 w-7 place-items-center rounded-lg bg-[var(--color-primary)] text-[var(--color-primary-fg)]">M</span>
          MCPLoom
        </Link>
        <WorkspaceSwitcher />
        <nav className="mt-4 space-y-1">
          {nav.map((item) => {
            const active = item.exact ? pathname === item.href : pathname.startsWith(item.href);
            return (
              <Link
                key={item.href}
                href={item.href}
                className={cn(
                  "flex items-center gap-3 rounded-[var(--radius)] px-3 py-2 text-sm",
                  active
                    ? "bg-[var(--color-muted)] font-medium"
                    : "text-[var(--color-muted-fg)] hover:bg-[var(--color-muted)] hover:text-[var(--color-fg)]",
                )}
              >
                <item.icon className="h-4 w-4" />
                {item.label}
              </Link>
            );
          })}
        </nav>
        <div className="mt-auto flex items-center justify-between px-2 pt-4">
          <div className="min-w-0">
            <p className="truncate text-sm font-medium">{user.name || user.email}</p>
            <p className="truncate text-xs text-[var(--color-muted-fg)]">{user.email}</p>
          </div>
          <div className="flex items-center">
            <ThemeToggle />
            <Button variant="ghost" size="icon" aria-label="Log out" onClick={logout}>
              <LogOut className="h-4 w-4" />
            </Button>
          </div>
        </div>
      </aside>
      <main className="flex-1 overflow-x-hidden">
        <div className="flex items-center gap-3 border-b p-3 md:hidden">
          <Button variant="ghost" size="icon" aria-label="Open menu" onClick={() => setMobileOpen(true)}>
            <Menu className="h-5 w-5" />
          </Button>
          <span className="flex items-center gap-2 font-semibold">
            <span className="grid h-6 w-6 place-items-center rounded-lg bg-[var(--color-primary)] text-[var(--color-primary-fg)] text-xs">M</span>
            MCPLoom
          </span>
        </div>
        <div className="mx-auto max-w-5xl px-6 py-8">{children}</div>
      </main>
    </div>
  );
}
