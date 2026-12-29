import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const fetchMock = vi.fn();
async function load(env: Record<string, string>) {
  vi.resetModules();
  for (const k of ["SUPABASE_URL", "SUPABASE_ANON_KEY", "ADMIN_DEV_LOGIN", "API_BASE_URL"]) vi.stubEnv(k, env[k] ?? "");
  return import("./auth");
}
const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status, headers: { "content-type": "application/json" } });
const sb = { SUPABASE_URL: "https://x.supabase.test", SUPABASE_ANON_KEY: "anon-key" };
beforeEach(() => { fetchMock.mockReset(); vi.stubGlobal("fetch", fetchMock); });
afterEach(() => vi.unstubAllGlobals() && vi.unstubAllEnvs());

describe("client sign-in with Supabase", () => {
  it("returns the session on success", async () => {
    fetchMock.mockResolvedValue(json(200, { access_token: "a", refresh_token: "r", expires_in: 1800 }));
    const { authenticateClient } = await load(sb);
    expect(await authenticateClient("a@b.co", "pw")).toEqual({ ok: true, accessToken: "a", refreshToken: "r", expiresIn: 1800 });
    expect(fetchMock.mock.calls[0][0]).toBe("https://x.supabase.test/auth/v1/token?grant_type=password");
    expect(fetchMock.mock.calls[0][1].headers.apikey).toBe("anon-key");
  });
  it("gives one message for every kind of failure, so it never says which part was wrong", async () => {
    fetchMock.mockResolvedValue(json(400, { error: "invalid_grant", error_description: "Invalid login credentials" }));
    const { authenticateClient } = await load(sb);
    expect(await authenticateClient("a@b.co", "bad")).toEqual({ ok: false, message: "Email or password is incorrect." });
  });
  it("reports an unreachable service plainly", async () => {
    fetchMock.mockRejectedValue(new Error("offline"));
    const { authenticateClient } = await load(sb);
    const r = await authenticateClient("a@b.co", "pw");
    expect(r.ok).toBe(false);
    expect((r as { message: string }).message).toMatch(/could not reach/i);
  });
});

describe("client sign-in in development", () => {
  it("uses the portal stand-in, with email only, only when Supabase is not configured and dev login is on", async () => {
    fetchMock.mockResolvedValue(json(200, { data: { accessToken: "dev-tok", expiresAt: new Date(Date.now() + 3600_000).toISOString() } }));
    const { authenticateClient } = await load({ ADMIN_DEV_LOGIN: "true", API_BASE_URL: "http://api.test" });
    const r = await authenticateClient("e2e-ca@test.local", "");
    expect(r.ok && r.accessToken).toBe("dev-tok");
    expect(fetchMock.mock.calls[0][0]).toBe("http://api.test/api/v1/dev/portal-login");
  });
  it("is off when Supabase is configured, even if the flag is set", async () => {
    fetchMock.mockResolvedValue(json(400, {}));
    const { authenticateClient } = await load({ ...sb, ADMIN_DEV_LOGIN: "true" });
    await authenticateClient("a@b.co", "pw");
    expect(fetchMock.mock.calls[0][0]).toContain("supabase.test");
    expect(fetchMock.mock.calls.some((c) => String(c[0]).includes("/dev/"))).toBe(false);
  });
  it("refuses plainly when nothing is configured", async () => {
    const { authenticateClient } = await load({});
    const r = await authenticateClient("a@b.co", "pw");
    expect(r).toEqual({ ok: false, message: "Sign-in is not configured for this environment." });
    expect(fetchMock).not.toHaveBeenCalled();
  });
});

describe("client sign-up", () => {
  it("with email confirmation on, asks the person to confirm and does not sign them in", async () => {
    fetchMock.mockResolvedValue(json(200, { id: "u1", email: "a@b.co" }));
    const { signUpClient } = await load(sb);
    expect(await signUpClient("a@b.co", "longenough1")).toEqual({ ok: true, signedIn: false });
    expect(fetchMock.mock.calls[0][0]).toBe("https://x.supabase.test/auth/v1/signup");
  });
  it("signs in at once only if Supabase itself returns a session", async () => {
    fetchMock.mockResolvedValue(json(200, { access_token: "a", refresh_token: "r", expires_in: 900 }));
    const { signUpClient } = await load(sb);
    expect(await signUpClient("a@b.co", "longenough1")).toEqual({ ok: true, signedIn: true, accessToken: "a", refreshToken: "r", expiresIn: 900 });
  });
  it("does not reveal why a sign-up failed", async () => {
    fetchMock.mockResolvedValue(json(422, { msg: "User already registered" }));
    const { signUpClient } = await load(sb);
    const r = await signUpClient("a@b.co", "longenough1");
    expect(r.ok).toBe(false);
    expect(JSON.stringify(r)).not.toMatch(/already registered/i);
  });
  it("in development creates the stand-in login and signs in", async () => {
    fetchMock.mockImplementation(async (url: string) => String(url).endsWith("/dev/portal-signup") ? json(200, { data: { created: true } }) : json(200, { data: { accessToken: "dev", expiresAt: new Date(Date.now() + 3600_000).toISOString() } }));
    const { signUpClient } = await load({ ADMIN_DEV_LOGIN: "true", API_BASE_URL: "http://api.test" });
    const r = await signUpClient("new@test.local", "longenough1");
    expect(r.ok && r.signedIn).toBe(true);
    expect(fetchMock.mock.calls.map((c) => c[0])).toEqual(["http://api.test/api/v1/dev/portal-signup", "http://api.test/api/v1/dev/portal-login"]);
  });
  it("refuses plainly when nothing is configured", async () => {
    const { signUpClient } = await load({});
    expect(await signUpClient("a@b.co", "longenough1")).toEqual({ ok: false, message: "Sign-up is not configured for this environment." });
  });
});
