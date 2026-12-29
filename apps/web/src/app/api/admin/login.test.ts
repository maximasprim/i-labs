import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const { authenticate } = vi.hoisted(() => ({ authenticate: vi.fn() }));
vi.mock("@/lib/admin/auth", () => ({ authenticate }));

import { POST as login } from "./login/route";
import { POST as logout } from "./logout/route";

let n = 0;
const post = (fields: Record<string, string>, headers: Record<string, string> = {}, ip = `10.0.0.${++n}`) => {
  const fd = new FormData();
  for (const [k, v] of Object.entries(fields)) fd.set(k, v);
  return login(new Request("http://site.test/api/admin/login", { method: "POST", body: fd, headers: { host: "site.test", "x-forwarded-for": ip, ...headers } }));
};

beforeEach(() => { authenticate.mockReset(); });
afterEach(() => vi.unstubAllGlobals());

describe("login", () => {
  it("sets httpOnly strict cookies and redirects into the admin area", async () => {
    authenticate.mockResolvedValue({ ok: true, accessToken: "ACCESS", refreshToken: "REFRESH", expiresIn: 3600 });
    const res = await post({ email: "a@b.co", password: "pw" });
    expect(res.status).toBe(303);
    expect(new URL(res.headers.get("location")!).pathname).toBe("/admin");
    const cookies = res.headers.getSetCookie().join("\n");
    expect(cookies).toMatch(/pm_session=ACCESS/);
    expect(cookies).toMatch(/pm_refresh=REFRESH/);
    expect(cookies.match(/HttpOnly/gi)?.length).toBe(2);
    expect(cookies.match(/SameSite=strict/gi)?.length).toBe(2);
  });
  it("redirects back with a generic error and sets no cookies on failure", async () => {
    authenticate.mockResolvedValue({ ok: false, message: "Email or password is incorrect." });
    const res = await post({ email: "a@b.co", password: "bad" });
    expect(res.headers.get("location")).toContain("/admin/login?error=invalid");
    expect(res.headers.getSetCookie()).toHaveLength(0);
  });
  it("does not follow an off-site next parameter", async () => {
    authenticate.mockResolvedValue({ ok: true, accessToken: "A", expiresIn: 60 });
    for (const next of ["https://evil.test", "//evil.test", "/admin/../x"]) {
      const res = await post({ email: "a@b.co", password: "pw", next });
      expect(new URL(res.headers.get("location")!).host).toBe("site.test");
      expect(new URL(res.headers.get("location")!).pathname).toBe("/admin");
    }
  });
  it("honours a valid next path", async () => {
    authenticate.mockResolvedValue({ ok: true, accessToken: "A", expiresIn: 60 });
    const res = await post({ email: "a@b.co", password: "pw", next: "/admin/leads?status=new" });
    expect(res.headers.get("location")).toBe("http://site.test/admin/leads?status=new");
  });
  it("blocks cross-origin form posts", async () => {
    const res = await post({ email: "a@b.co", password: "pw" }, { origin: "http://evil.test" });
    expect(res.status).toBe(403);
    expect(authenticate).not.toHaveBeenCalled();
  });
  it("rate limits repeated attempts from one address", async () => {
    authenticate.mockResolvedValue({ ok: false, message: "Email or password is incorrect." });
    const results: string[] = [];
    for (let i = 0; i < 12; i++) results.push((await post({ email: "a@b.co", password: "x" }, {}, "203.0.113.9")).headers.get("location")!);
    expect(results[0]).toContain("error=invalid");
    expect(results[11]).toContain("error=rate");
    expect(authenticate.mock.calls.length).toBeLessThan(12);
  });
});

describe("logout", () => {
  it("clears both cookies and blocks cross-origin requests", async () => {
    const ok = await logout(new Request("http://site.test/api/admin/logout", { method: "POST", headers: { host: "site.test" } }));
    const c = ok.headers.getSetCookie().join("\n");
    expect(c).toMatch(/pm_session=;/);
    expect(c).toMatch(/pm_refresh=;/);
    const bad = await logout(new Request("http://site.test/api/admin/logout", { method: "POST", headers: { host: "site.test", origin: "http://evil.test" } }));
    expect(bad.status).toBe(403);
  });
});
