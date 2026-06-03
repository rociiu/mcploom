"use client";

import { Suspense, useEffect, useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import Link from "next/link";
import { teamApi, getToken } from "@/lib/api";
import { useSession } from "@/lib/session";
import { Button, Card, CardContent, CardHeader, CardTitle, Spinner } from "@/components/ui";

function AcceptInvite() {
  const params = useSearchParams();
  const router = useRouter();
  const { user, loading, refresh } = useSession();
  const token = params.get("token") ?? "";

  const [state, setState] = useState<"idle" | "accepting" | "done" | "error">("idle");
  const [message, setMessage] = useState("");

  useEffect(() => {
    if (loading) return;
    if (!token) {
      setState("error");
      setMessage("This invite link is missing its token.");
      return;
    }
    // Must be signed in (with the invited email) to accept.
    if (!user || !getToken()) {
      router.replace(`/login?next=${encodeURIComponent(`/invite?token=${token}`)}`);
      return;
    }
    if (state !== "idle") return;

    setState("accepting");
    teamApi
      .accept(token)
      .then(async (res) => {
        await refresh();
        setState("done");
        setMessage(`You've joined ${res.workspace.name}.`);
      })
      .catch((e: unknown) => {
        setState("error");
        setMessage(e instanceof Error ? e.message : "Could not accept this invitation.");
      });
  }, [loading, user, token, state, router, refresh]);

  return (
    <div className="grid min-h-screen place-items-center px-6">
      <Card className="w-full max-w-md">
        <CardHeader><CardTitle>Workspace invitation</CardTitle></CardHeader>
        <CardContent className="space-y-4">
          {(loading || state === "accepting" || state === "idle") && <Spinner />}
          {state === "done" && (
            <>
              <p className="text-sm">{message}</p>
              <Button onClick={() => router.push("/dashboard")}>Go to dashboard</Button>
            </>
          )}
          {state === "error" && (
            <>
              <p className="text-sm text-[var(--color-danger)]">{message}</p>
              <Link href="/dashboard" className="text-sm text-[var(--color-primary)] hover:underline">
                Back to dashboard
              </Link>
            </>
          )}
        </CardContent>
      </Card>
    </div>
  );
}

export default function InvitePage() {
  return (
    <Suspense fallback={<div className="grid min-h-screen place-items-center"><Spinner className="h-6 w-6" /></div>}>
      <AcceptInvite />
    </Suspense>
  );
}
