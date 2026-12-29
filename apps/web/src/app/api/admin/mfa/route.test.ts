import { afterEach, expect, it, vi } from "vitest";
import { POST } from "./route";

vi.mock("next/headers", () => ({ cookies: async () => ({ get: () => ({ value: "aal1-token" }) }) }));
afterEach(() => { vi.unstubAllGlobals(); vi.unstubAllEnvs(); });

const req = (body: unknown) => new Request("http://x.test/api/admin/mfa", { method: "POST", headers: { "x-requested-with": "pm-admin", host: "x.test" }, body: JSON.stringify(body) });

function supabase(factors: unknown[], verifyStatus = 200) {
  vi.stubEnv("SUPABASE_URL", "https://s.test"); vi.stubEnv("SUPABASE_ANON_KEY", "anon");
  vi.stubGlobal("fetch", vi.fn(async (url: string) => {
    if (url.endsWith("/user")) return Response.json({ factors });
    if (url.endsWith("/challenge")) return Response.json({ id: "c1" });
    if (url.endsWith("/verify")) return Response.json({ access_token: "aal2-token", refresh_token: "r", expires_in: 3600 }, { status: verifyStatus });
    return Response.json({ id: "f1", totp: { secret: "SECRET", uri: "otpauth://x" } });
  }));
}

it("starts a set-up only when there is no verified factor", async () => {
  supabase([]);
  expect((await (await POST(req({}))).json()).secret).toBe("SECRET");
  supabase([{ id: "f9", factor_type: "totp", status: "verified" }]);
  expect(await (await POST(req({}))).json()).toEqual({ factorId: "f9" });
});

it("upgrades the session only for an accepted code", async () => {
  const factor = [{ id: "f9", factor_type: "totp", status: "verified" }];
  supabase(factor, 422);
  const bad = await POST(req({ code: "000000" }));
  expect(bad.status).toBe(422);
  expect(bad.headers.get("set-cookie")).toBeNull();
  supabase(factor);
  expect((await POST(req({ code: "123456" }))).headers.get("set-cookie")).toContain("pm_session=aal2-token");
});
