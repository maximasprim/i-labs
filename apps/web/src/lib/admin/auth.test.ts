import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { authenticate, devLoginEnabled, refresh } from "./auth";

const ok = (body: unknown) => ({ ok: true, json: async () => body });
const fail = { ok: false, json: async () => ({}) };

beforeEach(() => {
  vi.stubEnv("SUPABASE_URL", "");
  vi.stubEnv("SUPABASE_ANON_KEY", "");
  vi.stubEnv("ADMIN_DEV_LOGIN", "");
});
afterEach(() => { vi.unstubAllEnvs(); vi.unstubAllGlobals(); });

describe("authenticate with Supabase", () => {
  beforeEach(() => { vi.stubEnv("SUPABASE_URL", "https://proj.supabase.co/"); vi.stubEnv("SUPABASE_ANON_KEY", "anon-key"); });

  it("returns tokens and calls the password grant with the anon key", async () => {
    const f = vi.fn().mockResolvedValue(ok({ access_token: "A", refresh_token: "R", expires_in: 1800 }));
    vi.stubGlobal("fetch", f);
    expect(await authenticate("a@b.co", "pw")).toEqual({ ok: true, accessToken: "A", refreshToken: "R", expiresIn: 1800 });
    expect(f.mock.calls[0][0]).toBe("https://proj.supabase.co/auth/v1/token?grant_type=password");
    expect(f.mock.calls[0][1].headers.apikey).toBe("anon-key");
  });
  it("gives one generic message for every credential failure", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(fail));
    const r = await authenticate("nobody@b.co", "wrong");
    expect(r).toEqual({ ok: false, message: "Email or password is incorrect." });
  });
  it("reports an unreachable service differently from bad credentials", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new Error("down")));
    expect((await authenticate("a@b.co", "pw") as { message: string }).message).toMatch(/could not reach/);
  });
  it("refreshes a session and returns null on failure", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce(ok({ access_token: "A2", refresh_token: "R2" })).mockResolvedValueOnce(fail));
    expect(await refresh("R")).toMatchObject({ accessToken: "A2", refreshToken: "R2", expiresIn: 3600 });
    expect(await refresh("R")).toBeNull();
  });
});

describe("dev login", () => {
  it("is off unless explicitly enabled", () => expect(devLoginEnabled()).toBe(false));
  it("is on in development when enabled and Supabase is not configured", () => {
    vi.stubEnv("ADMIN_DEV_LOGIN", "true");
    vi.stubEnv("NODE_ENV", "development");
    expect(devLoginEnabled()).toBe(true);
  });
  it("is never on in production, even if the flag is set", () => {
    vi.stubEnv("ADMIN_DEV_LOGIN", "true");
    vi.stubEnv("NODE_ENV", "production");
    expect(devLoginEnabled()).toBe(false);
  });
  it("is off when Supabase is configured", () => {
    vi.stubEnv("ADMIN_DEV_LOGIN", "true");
    vi.stubEnv("NODE_ENV", "development");
    vi.stubEnv("SUPABASE_URL", "https://p.supabase.co");
    vi.stubEnv("SUPABASE_ANON_KEY", "k");
    expect(devLoginEnabled()).toBe(false);
  });
  it("says so when nothing is configured", async () => {
    expect((await authenticate("a@b.co", "pw") as { message: string }).message).toMatch(/not configured/);
  });
});
