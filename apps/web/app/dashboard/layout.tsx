"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { LayoutDashboard, Plug, Wrench, FlaskConical, Settings, LogOut, Menu } from "lucide-react";
import { useSession } from "@/lib/session";
import { workspaceApi } from "@/lib/api";
import { Button, Input, Spinner } from "@/components/ui";
import { ThemeToggle } from "@/components/theme-toggle";
import { cn } from "@/lib/utils";

const nav = [
  { href: "/dashboard", label: "Overview", icon: LayoutDashboard, exact: true },
  { href: "/dashboard/integrations", label: "Integrations", icon: Plug },
  { href: "/dashboard/tools", label: "Tools", icon: Wrench },
  { href: "/dashboard/playground", label: "Playground", icon: FlaskConical },
  { href: "/dashboard/settings", label: "Settings", icon: Settings },
];

export default function DashboardLayout({ children }: { children: React.ReactNode }) {
  const { user, loading, logout } = useSession();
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

function WorkspaceSwitcher() {
  const { workspaces, activeWorkspace, setActiveWorkspace, refresh } = useSession();
  const [creating, setCreating] = useState(false);
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);

  async function create() {
    if (!name.trim()) return;
    setBusy(true);
    try {
      const { workspace } = await workspaceApi.create(name.trim());
      await refresh();
      setActiveWorkspace(workspace);
      setName("");
      setCreating(false);
    } finally {
      setBusy(false);
    }
  }

  if (workspaces.length === 0 || creating) {
    return (
      <div className="space-y-2 rounded-[var(--radius)] border p-3">
        <p className="text-xs text-[var(--color-muted-fg)]">
          {workspaces.length === 0 ? "Create your first workspace" : "New workspace"}
        </p>
        <Input placeholder="Acme Inc" value={name} onChange={(e) => setName(e.target.value)} />
        <div className="flex gap-2">
          <Button size="sm" className="flex-1" onClick={create} disabled={busy}>
            {busy ? <Spinner /> : "Create"}
          </Button>
          {workspaces.length > 0 && (
            <Button size="sm" variant="ghost" onClick={() => setCreating(false)}>Cancel</Button>
          )}
        </div>
      </div>
    );
  }

  return (
    <div className="rounded-[var(--radius)] border p-2">
      <select
        className="w-full bg-transparent px-1 py-1 text-sm focus:outline-none"
        value={activeWorkspace?.id ?? ""}
        onChange={(e) => {
          const ws = workspaces.find((w) => w.id === e.target.value);
          if (ws) setActiveWorkspace(ws);
        }}
      >
        {workspaces.map((w) => (
          <option key={w.id} value={w.id}>{w.name}</option>
        ))}
      </select>
      <button
        className="mt-1 w-full px-1 text-left text-xs text-[var(--color-primary)] hover:underline"
        onClick={() => setCreating(true)}
      >
        + New workspace
      </button>
    </div>
  );
}
