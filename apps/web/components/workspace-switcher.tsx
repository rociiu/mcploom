"use client";

import { useEffect, useRef, useState } from "react";
import { Check, ChevronsUpDown, Plus, Boxes } from "lucide-react";
import { useSession } from "@/lib/session";
import { Button } from "@/components/ui";
import { CreateWorkspaceDialog } from "@/components/create-workspace-dialog";
import { cn } from "@/lib/utils";

function Avatar({ name, className }: { name: string; className?: string }) {
  return (
    <span
      className={cn(
        "grid shrink-0 place-items-center rounded-md bg-[var(--color-primary)]/15 text-xs font-semibold uppercase text-[var(--color-primary)]",
        className,
      )}
    >
      {(name.trim()[0] ?? "?")}
    </span>
  );
}

export function WorkspaceSwitcher() {
  const { workspaces, activeWorkspace, setActiveWorkspace } = useSession();
  const [menuOpen, setMenuOpen] = useState(false);
  const [dialogOpen, setDialogOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);

  // Close the menu on outside click.
  useEffect(() => {
    if (!menuOpen) return;
    const onDown = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) setMenuOpen(false);
    };
    document.addEventListener("mousedown", onDown);
    return () => document.removeEventListener("mousedown", onDown);
  }, [menuOpen]);

  return (
    <div className="relative" ref={ref}>
      <button
        type="button"
        onClick={() => setMenuOpen((o) => !o)}
        aria-haspopup="listbox"
        aria-expanded={menuOpen}
        className="flex w-full items-center gap-2 rounded-[var(--radius)] border bg-[var(--color-card)] px-2 py-2 text-left text-sm transition-colors hover:bg-[var(--color-muted)]"
      >
        <Avatar name={activeWorkspace?.name ?? "?"} className="h-7 w-7" />
        <span className="min-w-0 flex-1">
          <span className="block truncate font-medium">
            {activeWorkspace?.name ?? "Select workspace"}
          </span>
          <span className="block truncate text-xs text-[var(--color-muted-fg)]">
            {workspaces.length} workspace{workspaces.length === 1 ? "" : "s"}
          </span>
        </span>
        <ChevronsUpDown className="h-4 w-4 shrink-0 text-[var(--color-muted-fg)]" />
      </button>

      {menuOpen && (
        <div
          role="listbox"
          className="absolute left-0 right-0 top-[calc(100%+4px)] z-20 overflow-hidden rounded-[var(--radius)] border bg-[var(--color-card)] shadow-lg"
        >
          <div className="max-h-64 overflow-y-auto p-1">
            {workspaces.map((w) => {
              const active = w.id === activeWorkspace?.id;
              return (
                <button
                  key={w.id}
                  role="option"
                  aria-selected={active}
                  onClick={() => {
                    setActiveWorkspace(w);
                    setMenuOpen(false);
                  }}
                  className="flex w-full items-center gap-2 rounded-[calc(var(--radius)-2px)] px-2 py-1.5 text-left text-sm hover:bg-[var(--color-muted)]"
                >
                  <Avatar name={w.name} className="h-6 w-6" />
                  <span className="min-w-0 flex-1 truncate">{w.name}</span>
                  {active && <Check className="h-4 w-4 shrink-0 text-[var(--color-primary)]" />}
                </button>
              );
            })}
          </div>
          <div className="border-t p-1">
            <button
              onClick={() => {
                setMenuOpen(false);
                setDialogOpen(true);
              }}
              className="flex w-full items-center gap-2 rounded-[calc(var(--radius)-2px)] px-2 py-1.5 text-left text-sm font-medium text-[var(--color-primary)] hover:bg-[var(--color-muted)]"
            >
              <span className="grid h-6 w-6 shrink-0 place-items-center rounded-md border border-dashed border-[var(--color-primary)]/40">
                <Plus className="h-3.5 w-3.5" />
              </span>
              Create workspace
            </button>
          </div>
        </div>
      )}

      <CreateWorkspaceDialog open={dialogOpen} onClose={() => setDialogOpen(false)} />
    </div>
  );
}

/**
 * FirstWorkspaceOnboarding is the full-screen first-run experience shown when a
 * user has no workspace yet — far more obvious than a cramped sidebar form.
 */
export function FirstWorkspaceOnboarding() {
  const [dialogOpen, setDialogOpen] = useState(false);
  return (
    <div className="grid min-h-screen place-items-center bg-grid p-6">
      <div className="w-full max-w-md rounded-[calc(var(--radius)+4px)] border bg-[var(--color-card)] p-8 text-center shadow-sm">
        <span className="mx-auto grid h-14 w-14 place-items-center rounded-2xl bg-[var(--color-primary)]/15 text-[var(--color-primary)]">
          <Boxes className="h-7 w-7" />
        </span>
        <h1 className="mt-5 text-2xl font-bold tracking-tight">Welcome to MCPLoom</h1>
        <p className="mx-auto mt-2 max-w-sm text-sm text-[var(--color-muted-fg)]">
          Create your first workspace to import an API and get a live MCP endpoint
          for your agents. You can add more workspaces anytime.
        </p>
        <Button size="lg" className="mt-6" onClick={() => setDialogOpen(true)}>
          <Plus className="h-4 w-4" /> Create your workspace
        </Button>
      </div>
      <CreateWorkspaceDialog open={dialogOpen} onClose={() => setDialogOpen(false)} />
    </div>
  );
}
