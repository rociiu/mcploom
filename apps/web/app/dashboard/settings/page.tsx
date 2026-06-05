"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Copy, Trash2, ArrowRight } from "lucide-react";
import { auditApi, teamApi, workspaceApi, type AuditLog, type Role } from "@/lib/api";
import { useSession } from "@/lib/session";
import { useToast, errMessage } from "@/components/toast";
import { Badge, Button, Card, CardContent, CardHeader, CardTitle, Input, Spinner } from "@/components/ui";

const ACTIVITY_PAGE_SIZE = 50;

export default function SettingsPage() {
  const { activeWorkspace, user } = useSession();
  const ws = activeWorkspace?.id;
  const qc = useQueryClient();

  const endpoint = useQuery({
    queryKey: ["endpoint", ws],
    queryFn: () => workspaceApi.endpoint(ws!),
    enabled: !!ws,
  });
  const toast = useToast();
  const toggleEndpoint = useMutation({
    mutationFn: (enabled: boolean) => workspaceApi.setEndpointEnabled(ws!, enabled),
    onSuccess: (res) => {
      qc.invalidateQueries({ queryKey: ["endpoint", ws] });
      toast.success(res.endpoint.enabled ? "Endpoint enabled" : "Endpoint disabled");
    },
    onError: (e) => toast.error(errMessage(e, "Could not update endpoint")),
  });
  const activity = useInfiniteQuery({
    queryKey: ["audit-logs", ws, "pages"],
    queryFn: ({ pageParam }) => auditApi.list(ws!, { limit: ACTIVITY_PAGE_SIZE, offset: pageParam }),
    initialPageParam: 0,
    getNextPageParam: (last, pages) =>
      last.audit_logs.length === ACTIVITY_PAGE_SIZE ? pages.length * ACTIVITY_PAGE_SIZE : undefined,
    enabled: !!ws,
  });

  if (!ws) return <p className="text-sm text-[var(--color-muted-fg)]">Select a workspace first.</p>;

  const auditLogs = activity.data?.pages.flatMap((page) => page.audit_logs) ?? [];

  return (
    <div className="space-y-6">
      <h1 className="text-2xl font-bold tracking-tight">Settings</h1>

      <Card>
        <CardHeader><CardTitle>Workspace</CardTitle></CardHeader>
        <CardContent className="space-y-2 text-sm">
          <Row label="Name" value={activeWorkspace?.name ?? ""} />
          <Row label="Slug" value={activeWorkspace?.slug ?? ""} mono />
        </CardContent>
      </Card>

      <Card>
        <CardHeader><CardTitle>MCP endpoint</CardTitle></CardHeader>
        <CardContent>
          {endpoint.isLoading ? <Spinner /> : (
            <div className="space-y-3">
              <div className="flex items-center gap-2">
                <code className="flex-1 truncate rounded-[var(--radius)] border bg-[var(--color-muted)] px-3 py-2 text-sm">
                  {endpoint.data?.url}
                </code>
                <Button variant="outline" size="icon" aria-label="Copy"
                  onClick={() => endpoint.data && navigator.clipboard.writeText(endpoint.data.url)}>
                  <Copy className="h-4 w-4" />
                </Button>
              </div>
              <div className="flex items-center justify-between">
                <Badge tone={endpoint.data?.endpoint.enabled ? "success" : "danger"}>
                  {endpoint.data?.endpoint.enabled ? "Enabled" : "Disabled"}
                </Badge>
                <Button
                  variant="outline"
                  size="sm"
                  disabled={toggleEndpoint.isPending}
                  onClick={() => toggleEndpoint.mutate(!endpoint.data?.endpoint.enabled)}
                >
                  {toggleEndpoint.isPending ? (
                    <Spinner />
                  ) : endpoint.data?.endpoint.enabled ? (
                    "Disable endpoint"
                  ) : (
                    "Enable endpoint"
                  )}
                </Button>
              </div>
              <p className="text-xs text-[var(--color-muted-fg)]">
                Disabling stops the endpoint from serving any agent requests (HTTP 403) without
                deleting your tools.
              </p>
            </div>
          )}
        </CardContent>
      </Card>

      <EndpointKeys wsID={ws} />

      <Team wsID={ws} />

      <Card>
        <CardHeader><CardTitle>Account</CardTitle></CardHeader>
        <CardContent className="space-y-2 text-sm">
          <Row label="Name" value={user?.name ?? ""} />
          <Row label="Email" value={user?.email ?? ""} />
        </CardContent>
      </Card>

      <Card>
        <CardHeader className="flex flex-row items-center justify-between">
          <CardTitle>Activity</CardTitle>
          <a
            href="/dashboard/activity"
            className="inline-flex items-center gap-1 text-sm font-medium text-[var(--color-muted-fg)] hover:text-[var(--color-fg)]"
          >
            View all <ArrowRight className="h-4 w-4" />
          </a>
        </CardHeader>
        <CardContent>
          {activity.isLoading ? (
            <Spinner />
          ) : auditLogs.length ? (
            <div className="space-y-3">
              <ul className="divide-y text-sm">
                {auditLogs.map((e) => (
                  <li key={e.id} className="flex items-center justify-between gap-3 py-2.5">
                    <span className="flex items-center gap-2">
                      <Badge tone="primary">{actionLabel(e.action)}</Badge>
                      <span className="truncate text-[var(--color-muted-fg)]">{e.target}</span>
                    </span>
                    <time className="shrink-0 text-xs text-[var(--color-muted-fg)]">
                      {new Date(e.created_at).toLocaleString()}
                    </time>
                  </li>
                ))}
              </ul>
              {activity.hasNextPage && (
                <div className="flex justify-center">
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => activity.fetchNextPage()}
                    disabled={activity.isFetchingNextPage}
                  >
                    {activity.isFetchingNextPage ? <Spinner /> : "Load more"}
                  </Button>
                </div>
              )}
            </div>
          ) : (
            <p className="text-sm text-[var(--color-muted-fg)]">No activity yet.</p>
          )}
        </CardContent>
      </Card>

      <DangerZone wsID={ws} />
    </div>
  );
}

// actionLabel turns "integration.spec_imported" into "Spec imported".
function actionLabel(action: AuditLog["action"]): string {
  const last = action.split(".").pop() ?? action;
  const words = last.replace(/_/g, " ");
  return words.charAt(0).toUpperCase() + words.slice(1);
}

const roleTone: Record<Role, "primary" | "success" | "neutral"> = {
  owner: "primary",
  admin: "success",
  member: "neutral",
};

function Team({ wsID }: { wsID: string }) {
  const qc = useQueryClient();
  const toast = useToast();
  const { user } = useSession();
  const [email, setEmail] = useState("");
  const [role, setRole] = useState<Role>("member");
  const [inviteLink, setInviteLink] = useState<string | null>(null);

  const members = useQuery({ queryKey: ["members", wsID], queryFn: () => teamApi.members(wsID) });
  const invites = useQuery({ queryKey: ["invitations", wsID], queryFn: () => teamApi.invitations(wsID) });

  const myRole = members.data?.members.find((m) => m.user_id === user?.id)?.role ?? "member";
  const canManage = myRole === "owner" || myRole === "admin";

  const invalidate = () => {
    qc.invalidateQueries({ queryKey: ["members", wsID] });
    qc.invalidateQueries({ queryKey: ["invitations", wsID] });
  };

  const invite = useMutation({
    mutationFn: () => teamApi.invite(wsID, email.trim(), role),
    onSuccess: (res) => { setInviteLink(res.accept_url); setEmail(""); invalidate(); toast.success("Invitation created"); },
    onError: (e) => toast.error(errMessage(e, "Could not create invitation")),
  });
  const changeRole = useMutation({
    mutationFn: (v: { id: string; role: Role }) => teamApi.updateRole(wsID, v.id, v.role),
    onSuccess: () => { invalidate(); toast.success("Role updated"); },
    onError: (e) => toast.error(errMessage(e, "Could not change role")),
  });
  const removeMember = useMutation({
    mutationFn: (id: string) => teamApi.removeMember(wsID, id),
    onSuccess: () => { invalidate(); toast.success("Member removed"); },
    onError: (e) => toast.error(errMessage(e, "Could not remove member")),
  });
  const revokeInvite = useMutation({
    mutationFn: (id: string) => teamApi.revokeInvitation(wsID, id),
    onSuccess: () => { invalidate(); toast.success("Invitation revoked"); },
    onError: (e) => toast.error(errMessage(e, "Could not revoke invitation")),
  });

  return (
    <Card>
      <CardHeader><CardTitle>Team</CardTitle></CardHeader>
      <CardContent className="space-y-4">
        {members.isLoading ? <Spinner /> : (
          <ul className="divide-y text-sm">
            {members.data?.members.map((m) => (
              <li key={m.user_id} className="flex items-center justify-between gap-3 py-2.5">
                <span className="min-w-0">
                  <span className="font-medium">{m.name || m.email}</span>
                  <span className="block truncate text-xs text-[var(--color-muted-fg)]">{m.email}</span>
                </span>
                <span className="flex items-center gap-2">
                  {canManage && m.user_id !== user?.id ? (
                    <select
                      className="rounded-[var(--radius)] border bg-transparent px-2 py-1 text-xs focus:outline-none"
                      value={m.role}
                      onChange={(e) => changeRole.mutate({ id: m.user_id, role: e.target.value as Role })}
                    >
                      {(["owner", "admin", "member"] as Role[]).map((r) => (
                        <option key={r} value={r} disabled={r === "owner" && myRole !== "owner"}>{r}</option>
                      ))}
                    </select>
                  ) : (
                    <Badge tone={roleTone[m.role]}>{m.role}</Badge>
                  )}
                  {canManage && m.user_id !== user?.id && (
                    <Button variant="ghost" size="icon" aria-label="Remove member"
                      onClick={() => { if (confirm(`Remove ${m.email} from this workspace?`)) removeMember.mutate(m.user_id); }}>
                      <Trash2 className="h-4 w-4 text-[var(--color-danger)]" />
                    </Button>
                  )}
                </span>
              </li>
            ))}
          </ul>
        )}

        {canManage && (
          <>
            <form className="flex flex-wrap gap-2" onSubmit={(e) => { e.preventDefault(); if (email.trim()) invite.mutate(); }}>
              <Input className="flex-1" type="email" placeholder="teammate@example.com" value={email} onChange={(e) => setEmail(e.target.value)} />
              <select className="rounded-[var(--radius)] border bg-transparent px-2 text-sm focus:outline-none"
                value={role} onChange={(e) => setRole(e.target.value as Role)}>
                <option value="member">member</option>
                <option value="admin">admin</option>
                {myRole === "owner" && <option value="owner">owner</option>}
              </select>
              <Button type="submit" disabled={invite.isPending}>{invite.isPending ? <Spinner /> : "Invite"}</Button>
            </form>

            {inviteLink && (
              <div className="space-y-2 rounded-[var(--radius)] border border-[var(--color-success)] bg-[var(--color-success)]/10 p-3">
                <p className="text-xs font-medium">Share this invite link (no email is sent):</p>
                <div className="flex items-center gap-2">
                  <code className="flex-1 truncate rounded bg-[var(--color-muted)] px-2 py-1 text-xs">{inviteLink}</code>
                  <Button variant="outline" size="icon" aria-label="Copy invite link"
                    onClick={() => navigator.clipboard.writeText(inviteLink)}>
                    <Copy className="h-4 w-4" />
                  </Button>
                  <Button variant="ghost" size="sm" onClick={() => setInviteLink(null)}>Done</Button>
                </div>
              </div>
            )}

            {invites.data?.invitations.length ? (
              <div>
                <p className="mb-1 text-xs font-medium text-[var(--color-muted-fg)]">Pending invitations</p>
                <ul className="divide-y text-sm">
                  {invites.data.invitations.map((i) => (
                    <li key={i.id} className="flex items-center justify-between py-2">
                      <span>{i.email} <Badge tone={roleTone[i.role]}>{i.role}</Badge></span>
                      <Button variant="ghost" size="sm" onClick={() => revokeInvite.mutate(i.id)}>Revoke</Button>
                    </li>
                  ))}
                </ul>
              </div>
            ) : null}
          </>
        )}
      </CardContent>
    </Card>
  );
}

function DangerZone({ wsID }: { wsID: string }) {
  const { user, refresh } = useSession();
  const router = useRouter();
  const members = useQuery({ queryKey: ["members", wsID], queryFn: () => teamApi.members(wsID) });
  const isOwner = members.data?.members.find((m) => m.user_id === user?.id)?.role === "owner";
  const [busy, setBusy] = useState(false);

  if (!isOwner) return null;

  async function destroy() {
    if (!confirm("Delete this workspace and everything in it? This cannot be undone.")) return;
    setBusy(true);
    try {
      await workspaceApi.remove(wsID);
      await refresh();
      router.push("/dashboard");
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card className="border-[var(--color-danger)]">
      <CardHeader><CardTitle className="text-[var(--color-danger)]">Danger zone</CardTitle></CardHeader>
      <CardContent className="flex items-center justify-between gap-3">
        <p className="text-sm text-[var(--color-muted-fg)]">
          Permanently delete this workspace, its integrations, tools, and keys.
        </p>
        <Button variant="danger" disabled={busy} onClick={destroy}>
          {busy ? <Spinner /> : "Delete workspace"}
        </Button>
      </CardContent>
    </Card>
  );
}

function EndpointKeys({ wsID }: { wsID: string }) {
  const qc = useQueryClient();
  const toast = useToast();
  const [name, setName] = useState("");
  const [freshToken, setFreshToken] = useState<string | null>(null);

  const keys = useQuery({
    queryKey: ["endpoint-keys", wsID],
    queryFn: () => workspaceApi.listKeys(wsID),
  });
  const create = useMutation({
    mutationFn: (n: string) => workspaceApi.createKey(wsID, n),
    onSuccess: (res) => {
      setFreshToken(res.token);
      setName("");
      qc.invalidateQueries({ queryKey: ["endpoint-keys", wsID] });
      toast.success("Access key created");
    },
    onError: (e) => toast.error(errMessage(e, "Could not create key")),
  });
  const revoke = useMutation({
    mutationFn: (id: string) => workspaceApi.revokeKey(wsID, id),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["endpoint-keys", wsID] });
      toast.success("Key revoked");
    },
    onError: (e) => toast.error(errMessage(e, "Could not revoke key")),
  });

  const active = keys.data?.keys.filter((k) => !k.revoked_at) ?? [];

  return (
    <Card>
      <CardHeader><CardTitle>Access keys</CardTitle></CardHeader>
      <CardContent className="space-y-4">
        <p className="text-sm text-[var(--color-muted-fg)]">
          {active.length === 0
            ? "No keys — the MCP endpoint is open. Create a key to require authentication."
            : "Agents must send one of these keys as a Bearer token to reach the MCP endpoint."}
        </p>

        {freshToken && (
          <div className="space-y-2 rounded-[var(--radius)] border border-[var(--color-success)] bg-[var(--color-success)]/10 p-3">
            <p className="text-xs font-medium">Copy this key now — it will not be shown again.</p>
            <div className="flex items-center gap-2">
              <code className="flex-1 truncate rounded bg-[var(--color-muted)] px-2 py-1 text-sm">{freshToken}</code>
              <Button variant="outline" size="icon" aria-label="Copy key"
                onClick={() => navigator.clipboard.writeText(freshToken)}>
                <Copy className="h-4 w-4" />
              </Button>
              <Button variant="ghost" size="sm" onClick={() => setFreshToken(null)}>Done</Button>
            </div>
          </div>
        )}

        <form
          className="flex gap-2"
          onSubmit={(e) => { e.preventDefault(); create.mutate(name.trim() || "default"); }}
        >
          <Input placeholder="Key name (e.g. claude-desktop)" value={name} onChange={(e) => setName(e.target.value)} />
          <Button type="submit" className="min-w-24 shrink-0 whitespace-nowrap" disabled={create.isPending}>
            {create.isPending ? <Spinner /> : "Create key"}
          </Button>
        </form>

        {keys.isLoading ? (
          <Spinner />
        ) : keys.data?.keys.length ? (
          <ul className="divide-y text-sm">
            {keys.data.keys.map((k) => (
              <li key={k.id} className="flex items-center justify-between gap-3 py-2.5">
                <span className="min-w-0">
                  <code className="font-medium">{k.prefix}…</code>{" "}
                  <span className="text-[var(--color-muted-fg)]">{k.name}</span>
                  <span className="block text-xs text-[var(--color-muted-fg)]">
                    {k.last_used_at ? `last used ${new Date(k.last_used_at).toLocaleString()}` : "never used"}
                  </span>
                </span>
                {k.revoked_at ? (
                  <Badge tone="danger">revoked</Badge>
                ) : (
                  <Button variant="ghost" size="icon" aria-label="Revoke key"
                    disabled={revoke.isPending}
                    onClick={() => { if (confirm(`Revoke key ${k.prefix}…? Agents using it will lose access.`)) revoke.mutate(k.id); }}>
                    <Trash2 className="h-4 w-4 text-[var(--color-danger)]" />
                  </Button>
                )}
              </li>
            ))}
          </ul>
        ) : null}
      </CardContent>
    </Card>
  );
}

function Row({ label, value, mono }: { label: string; value: string; mono?: boolean }) {
  return (
    <div className="flex items-center justify-between border-b py-2 last:border-0">
      <span className="text-[var(--color-muted-fg)]">{label}</span>
      <span className={mono ? "font-mono" : ""}>{value}</span>
    </div>
  );
}
