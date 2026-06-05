"use client";

import { useInfiniteQuery } from "@tanstack/react-query";
import { auditApi, type AuditLog } from "@/lib/api";
import { useSession } from "@/lib/session";
import { Badge, Button, Card, CardContent, CardHeader, CardTitle, Spinner } from "@/components/ui";

const ACTIVITY_PAGE_SIZE = 100;

export default function ActivityPage() {
  const { activeWorkspace } = useSession();
  const ws = activeWorkspace?.id;

  const activity = useInfiniteQuery({
    queryKey: ["audit-logs", ws, "all"],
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
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight">Activity</h1>
          <p className="text-sm text-[var(--color-muted-fg)]">{activeWorkspace?.name}</p>
        </div>
      </div>

      <Card>
        <CardContent>
          {activity.isLoading ? (
            <div className="py-12 text-center"><Spinner /></div>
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
            <p className="py-12 text-center text-sm text-[var(--color-muted-fg)]">No activity yet.</p>
          )}
        </CardContent>
      </Card>
    </div>
  );
}

function actionLabel(action: AuditLog["action"]): string {
  const last = action.split(".").pop() ?? action;
  const words = last.replace(/_/g, " ");
  return words.charAt(0).toUpperCase() + words.slice(1);
}