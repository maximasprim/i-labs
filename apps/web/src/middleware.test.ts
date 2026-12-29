import { afterEach, describe, expect, it, vi } from "vitest";
import { NextRequest } from "next/server";

const { refresh } = vi.hoisted(() => ({ refresh: vi.fn() }));
vi.mock("@/lib/admin/auth", () => ({ refresh }));
import { middleware } from "./middleware";

const jwt = (exp: number) => `x.${Buffer.from(JSON.stringify({ exp })).toString("base64url")}.y`;
const req = (path: string, cookies: Record<string, string> = {}) =>
  new NextRequest(`http://site.test${path}`, { headers: { cookie: Object.entries(cookies).map(([k, v]) => `${k}=${v}`).join("; ") } });
const future = () => jwt(Math.floor(Date.now() / 1000) + 3600);
const past = () => jwt(Math.floor(Date.now() / 1000) - 60);
const where = (res: Response) => { const l = res.headers.get("location"); return l ? new URL(l).pathname + new URL(l).search : null; };
afterEach(() => refresh.mockReset());

describe("client portal gate", () => {
  it("lets anyone open sign in, sign up and the invitation page", async () => {
    for (const p of ["/portal/login", "/portal/signup", "/portal/accept?token=abc"]) {
      const res = await middleware(req(p));
      expect(res.headers.get("location"), p).toBeNull();
    }
  });
  it("sends a signed-out visitor to portal sign-in and remembers where they were going, including an invitation secret", async () => {
    expect(where(await middleware(req("/portal")))).toBe("/portal/login?next=%2Fportal");
    expect(where(await middleware(req("/portal/projects/abc")))).toBe("/portal/login?next=%2Fportal%2Fprojects%2Fabc");
  });
  it("lets a signed-in client through using the portal's own cookie, never the staff one", async () => {
    expect((await middleware(req("/portal", { pm_client: future() }))).headers.get("location")).toBeNull();
    expect(where(await middleware(req("/portal", { pm_session: future() })))).toContain("/portal/login"); // a staff session is not a client session
    expect(where(await middleware(req("/admin", { pm_client: future() })))).toContain("/admin/login"); // and the reverse
  });
  it("refreshes an expired client session from the portal refresh cookie and stores the new tokens under the portal names", async () => {
    refresh.mockResolvedValue({ accessToken: "NEW", refreshToken: "NEWR", expiresIn: 3600 });
    const res = await middleware(req("/portal", { pm_client: past(), pm_client_refresh: "old" }));
    expect(refresh).toHaveBeenCalledWith("old");
    const set = res.headers.getSetCookie().join("\n");
    expect(set).toMatch(/pm_client=NEW/); expect(set).toMatch(/pm_client_refresh=NEWR/); expect(set).not.toMatch(/pm_session/);
  });
  it("sends them to sign in when the session cannot be refreshed", async () => {
    refresh.mockResolvedValue(null);
    expect(where(await middleware(req("/portal", { pm_client: past(), pm_client_refresh: "old" })))).toContain("/portal/login");
    expect(where(await middleware(req("/portal", { pm_client: past() })))).toContain("/portal/login");
  });
  it("marks every portal response private: not indexed, not cached, and never sends the invitation secret to another site in a Referer", async () => {
    for (const p of ["/portal/login", "/portal/accept?token=SECRET", "/portal"]) {
      const res = await middleware(req(p, { pm_client: future() }));
      expect(res.headers.get("x-robots-tag"), p).toBe("noindex, nofollow");
      expect(res.headers.get("cache-control"), p).toBe("no-store");
      expect(res.headers.get("referrer-policy"), p).toBe("same-origin"); // never "no-referrer": that makes browsers send "Origin: null" on form posts, which sign-in and sign-out would refuse
    }
  });
});

describe("staff gate is unchanged", () => {
  it("still guards the admin area with the staff cookie", async () => {
    expect((await middleware(req("/admin/login"))).headers.get("location")).toBeNull();
    expect(where(await middleware(req("/admin/leads")))).toBe("/admin/login?next=%2Fadmin%2Fleads");
    expect((await middleware(req("/admin/leads", { pm_session: future() }))).headers.get("location")).toBeNull();
    expect((await middleware(req("/admin/leads", { pm_session: future() }))).headers.get("referrer-policy")).toBeNull();
  });
});
