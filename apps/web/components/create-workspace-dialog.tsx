"use client";

import { useEffect, useState } from "react";
import { Boxes, ArrowRight } from "lucide-react";
import { workspaceApi, type Workspace } from "@/lib/api";
import { useSession } from "@/lib/session";
import { useToast, errMessage } from "@/components/toast";
import { Button, Dialog, Input, Label, Spinner } from "@/components/ui";

/** Mirror of the backend slugify so users see the readable endpoint prefix. */
function slugify(name: string): string {
  return name
    .toLowerCase()
    .trim()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "") || "workspace";
}

export function CreateWorkspaceDialog({
  open,
  onClose,
  onCreated,
}: {
  open: boolean;
  onClose: () => void;
  onCreated?: (ws: Workspace) => void;
}) {
  const { refresh, setActiveWorkspace } = useSession();
  const toast = useToast();
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // Reset when the dialog is (re)opened.
  useEffect(() => {
    if (open) {
      setName("");
      setError(null);
      setBusy(false);
    }
  }, [open]);
  const slug = slugify(name);

  async function submit() {
    const trimmed = name.trim();
    if (!trimmed || busy) return;
    setBusy(true);
    setError(null);
    try {
      const { workspace } = await workspaceApi.create(trimmed);
      await refresh();
      setActiveWorkspace(workspace);
      toast.success(`Workspace “${workspace.name}” created`);
      onCreated?.(workspace);
      onClose();
    } catch (e) {
      const msg = errMessage(e, "Could not create workspace");
      setError(msg);
      toast.error(msg);
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} onClose={onClose} labelledBy="create-ws-title">
      <div className="p-6">
        <div className="flex items-center gap-3">
          <span className="grid h-10 w-10 shrink-0 place-items-center rounded-[var(--radius)] bg-[var(--color-primary)]/15 text-[var(--color-primary)]">
            <Boxes className="h-5 w-5" />
          </span>
          <div>
            <h2 id="create-ws-title" className="text-lg font-semibold">Create a workspace</h2>
            <p className="text-sm text-[var(--color-muted-fg)]">
              A workspace isolates its integrations, tools, and MCP endpoint.
            </p>
          </div>
        </div>

        <div className="mt-5 space-y-1.5">
          <Label htmlFor="ws-name">Workspace name</Label>
          <Input
            id="ws-name"
            autoFocus
            placeholder="Acme Inc"
            value={name}
            onChange={(e) => setName(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") submit();
            }}
            aria-invalid={!!error}
          />

          {/* The opaque endpoint suffix is generated server-side when the workspace is created. */}
          <div className="flex items-center gap-2 pt-1 text-xs text-[var(--color-muted-fg)]">
            <span className="shrink-0">MCP endpoint:</span>
            <code className="truncate rounded bg-[var(--color-muted)] px-1.5 py-0.5 font-mono">
              /mcp/{slug}-<span className="opacity-60">••••••••••••••••••••••••</span>
            </code>
          </div>

          {error && <p className="pt-1 text-sm text-[var(--color-danger)]">{error}</p>}
        </div>
      </div>

      <div className="flex justify-end gap-2 border-t px-6 py-4">
        <Button variant="ghost" onClick={onClose} disabled={busy}>Cancel</Button>
        <Button onClick={submit} disabled={busy || !name.trim()}>
          {busy ? <Spinner /> : <>Create workspace <ArrowRight className="h-4 w-4" /></>}
        </Button>
      </div>
    </Dialog>
  );
}
