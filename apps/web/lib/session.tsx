"use client";

import { createContext, useContext, useEffect, useState, type ReactNode } from "react";
import { useRouter } from "next/navigation";
import { authApi, setToken, getToken, type User, type Workspace } from "./api";

interface SessionValue {
  user: User | null;
  workspaces: Workspace[];
  activeWorkspace: Workspace | null;
  setActiveWorkspace: (ws: Workspace) => void;
  loading: boolean;
  refresh: () => Promise<void>;
  logout: () => void;
}

const SessionContext = createContext<SessionValue | null>(null);

const ACTIVE_WS_KEY = "conduit_active_ws";

export function SessionProvider({ children }: { children: ReactNode }) {
  const router = useRouter();
  const [user, setUser] = useState<User | null>(null);
  const [workspaces, setWorkspaces] = useState<Workspace[]>([]);
  const [activeWorkspace, setActive] = useState<Workspace | null>(null);
  const [loading, setLoading] = useState(true);

  async function refresh() {
    if (!getToken()) {
      setUser(null);
      setLoading(false);
      return;
    }
    try {
      const { user, workspaces } = await authApi.me();
      setUser(user);
      setWorkspaces(workspaces ?? []);
      const savedId = typeof window !== "undefined" ? localStorage.getItem(ACTIVE_WS_KEY) : null;
      const next = workspaces?.find((w) => w.id === savedId) ?? workspaces?.[0] ?? null;
      setActive(next);
    } catch {
      setToken(null);
      setUser(null);
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    void refresh();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  function setActiveWorkspace(ws: Workspace) {
    setActive(ws);
    if (typeof window !== "undefined") localStorage.setItem(ACTIVE_WS_KEY, ws.id);
  }

  function logout() {
    setToken(null);
    setUser(null);
    setWorkspaces([]);
    setActive(null);
    router.push("/login");
  }

  return (
    <SessionContext.Provider
      value={{ user, workspaces, activeWorkspace, setActiveWorkspace, loading, refresh, logout }}
    >
      {children}
    </SessionContext.Provider>
  );
}

export function useSession() {
  const ctx = useContext(SessionContext);
  if (!ctx) throw new Error("useSession must be used within SessionProvider");
  return ctx;
}
