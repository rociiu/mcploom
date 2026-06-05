import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError, authApi, getToken, setToken } from "./api";

function mockFetch(status: number, body: unknown) {
  return vi.fn().mockResolvedValue({
    ok: status >= 200 && status < 300,
    status,
    statusText: "",
    text: async () => (body === undefined ? "" : JSON.stringify(body)),
  } as Response);
}

function mockTextFetch(status: number, body: string) {
  return vi.fn().mockResolvedValue({
    ok: status >= 200 && status < 300,
    status,
    statusText: "Server Error",
    text: async () => body,
  } as Response);
}

afterEach(() => {
  vi.restoreAllMocks();
  setToken(null);
});

describe("api client", () => {
  it("parses a JSON success response", async () => {
    vi.stubGlobal("fetch", mockFetch(200, { token: "t1", user: { id: "u1", email: "a@b.c", name: "A" } }));
    const res = await authApi.login({ email: "a@b.c", password: "x" });
    expect(res.token).toBe("t1");
    expect(res.user.email).toBe("a@b.c");
  });

  it("throws ApiError with the server message on non-2xx", async () => {
    vi.stubGlobal("fetch", mockFetch(401, { error: "invalid email or password" }));
    await expect(authApi.login({ email: "a@b.c", password: "x" })).rejects.toMatchObject({
      status: 401,
      message: "invalid email or password",
    });
    await expect(authApi.login({ email: "a@b.c", password: "x" })).rejects.toBeInstanceOf(ApiError);
  });

  it("handles non-JSON error responses", async () => {
    vi.stubGlobal("fetch", mockTextFetch(502, "bad gateway"));
    await expect(authApi.login({ email: "a@b.c", password: "x" })).rejects.toMatchObject({
      status: 502,
      message: "bad gateway",
    });
  });

  it("attaches the bearer token when set", async () => {
    const fetchMock = mockFetch(200, { user: { id: "u1", email: "a@b.c", name: "A" }, workspaces: [] });
    vi.stubGlobal("fetch", fetchMock);
    setToken("secret-token");
    await authApi.me();
    const [, init] = fetchMock.mock.calls[0];
    expect((init as RequestInit).headers).toMatchObject({ Authorization: "Bearer secret-token" });
  });

  it("stores and clears the token", () => {
    setToken("abc");
    expect(getToken()).toBe("abc");
    setToken(null);
    expect(getToken()).toBeNull();
  });
});
