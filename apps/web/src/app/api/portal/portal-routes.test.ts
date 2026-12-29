import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const { authenticateClient, signUpClient } = vi.hoisted(() => ({ authenticateClient: vi.fn(), signUpClient: vi.fn() }));
const state = vi.hoisted(() => ({ token: "client-tok" as string | undefined }));
vi.mock("@/lib/portal/auth", () => ({ authenticateClient, signUpClient }));
vi.mock("next/headers", () => ({ cookies: () => ({ get: (n: string) => (n === "pm_client" && state.token ? { value: state.token } : undefined) }) }));

import { POST as login } from "./login/route";
import { POST as signup } from "./signup/route";
import { POST as logout } from "./logout/route";
import { GET, POST as proxyPost } from "./[...path]/route";

let n = 0;
const form = (url: string, fields: Record<string, string>, headers: Record<string, string> = {}, ip = `10.1.0.${++n}`) => {
  const fd = new FormData();
  for (const [k, v] of Object.entries(fields)) fd.set(k, v);
  return new Request(url, { method: "POST", body: fd, headers: { host: "site.test", "x-forwarded-for": ip, ...headers } });
};
const loc = (res: Response) => { const u = new URL(res.headers.get("location")!); return u.pathname + u.search; };
beforeEach(() => { authenticateClient.mockReset(); signUpClient.mockReset(); state.token = "client-tok"; });
afterEach(() => vi.unstubAllGlobals());

describe("client sign-in", () => {
  it("sets httpOnly strict cookies under the portal's OWN names and goes to the portal", async () => {
    authenticateClient.mockResolvedValue({ ok: true, accessToken: "ACCESS", refreshToken: "REFRESH", expiresIn: 3600 });
    const res = await login(form("http://site.test/api/portal/login", { email: "a@b.co", password: "pw" }));
    expect(res.status).toBe(303);
    expect(loc(res)).toBe("/portal");
    const cookies = res.headers.getSetCookie().join("\n");
    expect(cookies).toMatch(/pm_client=ACCESS/);
    expect(cookies).toMatch(/pm_client_refresh=REFRESH/);
    expect(cookies).not.toMatch(/pm_session|pm_refresh=/); // never the staff cookies
    expect(cookies.match(/HttpOnly/gi)?.length).toBe(2);
    expect(cookies.match(/SameSite=strict/gi)?.length).toBe(2);
  });
  it("returns to the invitation after sign-in", async () => {
    authenticateClient.mockResolvedValue({ ok: true, accessToken: "A", expiresIn: 60 });
    const res = await login(form("http://site.test/api/portal/login", { email: "a@b.co", password: "pw", next: "/portal/accept?token=abc-DEF_123" }));
    expect(loc(res)).toBe("/portal/accept?token=abc-DEF_123");
  });
  it("goes back to sign-in with a generic error and no cookies when it fails", async () => {
    authenticateClient.mockResolvedValue({ ok: false, message: "Email or password is incorrect." });
    const res = await login(form("http://site.test/api/portal/login", { email: "a@b.co", password: "bad" }));
    expect(loc(res)).toBe("/portal/login?error=invalid");
    expect(res.headers.getSetCookie()).toHaveLength(0);
  });
  it("never follows an off-site or staff next address", async () => {
    authenticateClient.mockResolvedValue({ ok: true, accessToken: "A", expiresIn: 60 });
    for (const next of ["https://evil.test", "//evil.test", "/admin", "/portal/../admin", "/portal/login"]) {
      expect(loc(await login(form("http://site.test/api/portal/login", { email: "a@b.co", password: "pw", next }))), next).toBe("/portal");
    }
  });
  it("refuses a request from another site, and a missing email", async () => {
    expect((await login(form("http://site.test/api/portal/login", { email: "a@b.co", password: "pw" }, { origin: "http://evil.test" }))).status).toBe(403);
    expect(authenticateClient).not.toHaveBeenCalled();
    expect(loc(await login(form("http://site.test/api/portal/login", { email: "", password: "pw" })))).toBe("/portal/login?error=invalid");
  });
  it("slows repeated attempts from one address", async () => {
    authenticateClient.mockResolvedValue({ ok: false, message: "Email or password is incorrect." });
    let last = "";
    for (let i = 0; i < 12; i++) last = loc(await login(form("http://site.test/api/portal/login", { email: "a@b.co", password: "x" }, {}, "10.9.9.9")));
    expect(last).toBe("/portal/login?error=rate");
  });
});

describe("client sign-up", () => {
  it("asks the person to confirm their email, without signing them in, keeping the invitation to come back to", async () => {
    signUpClient.mockResolvedValue({ ok: true, signedIn: false });
    const res = await signup(form("http://site.test/api/portal/signup", { email: "a@b.co", password: "longenough1", next: "/portal/accept?token=abc-DEF_123" }));
    expect(loc(res)).toBe("/portal/signup?sent=1&next=%2Fportal%2Faccept%3Ftoken%3Dabc-DEF_123");
    expect(res.headers.getSetCookie()).toHaveLength(0);
  });
  it("signs in at once when the account is confirmed immediately (development)", async () => {
    signUpClient.mockResolvedValue({ ok: true, signedIn: true, accessToken: "T", expiresIn: 600 });
    const res = await signup(form("http://site.test/api/portal/signup", { email: "a@b.co", password: "longenough1" }));
    expect(loc(res)).toBe("/portal");
    expect(res.headers.getSetCookie().join("\n")).toMatch(/pm_client=T/);
  });
  it("checks the email and the password before asking anyone", async () => {
    expect(loc(await signup(form("http://site.test/api/portal/signup", { email: "nope", password: "longenough1" })))).toBe("/portal/signup?error=email");
    expect(loc(await signup(form("http://site.test/api/portal/signup", { email: "a@b.co", password: "short" })))).toBe("/portal/signup?error=password");
    expect(signUpClient).not.toHaveBeenCalled();
  });
  it("does not say why a sign-up failed, and refuses other origins", async () => {
    signUpClient.mockResolvedValue({ ok: false, message: "We could not create the account. Use a password of at least 8 characters, or sign in if you already have one." });
    expect(loc(await signup(form("http://site.test/api/portal/signup", { email: "a@b.co", password: "longenough1" })))).toBe("/portal/signup?error=failed");
    expect((await signup(form("http://site.test/api/portal/signup", { email: "a@b.co", password: "longenough1" }, { origin: "http://evil.test" }))).status).toBe(403);
  });
});

describe("client sign-out", () => {
  it("clears only the portal cookies and returns to sign-in", async () => {
    const res = await logout(new Request("http://site.test/api/portal/logout", { method: "POST", headers: { host: "site.test" } }));
    expect(loc(res)).toBe("/portal/login");
    const cookies = res.headers.getSetCookie().join("\n");
    expect(cookies).toMatch(/pm_client=;/); expect(cookies).toMatch(/pm_client_refresh=;/); expect(cookies).not.toMatch(/pm_session/);
  });
  it("refuses another origin", async () => {
    expect((await logout(new Request("http://site.test/api/portal/logout", { method: "POST", headers: { host: "site.test", origin: "http://evil.test" } }))).status).toBe(403);
  });
});

describe("portal proxy", () => {
  const upstream = vi.fn();
  const csrf = { "x-requested-with": "pm-portal", origin: "http://site.test", "content-type": "application/json" };
  const call = (method: string, path: string, init: { headers?: Record<string, string>; body?: string } = {}) =>
    (method === "GET" ? GET : proxyPost)(new Request(`http://site.test/api/portal/${path}`, { method, headers: { host: "site.test", ...init.headers }, body: init.body }), { params: Promise.resolve({ path: path.split("/") }) });
  beforeEach(() => { upstream.mockReset().mockResolvedValue(new Response(JSON.stringify({ data: { ok: true } }), { status: 200, headers: { "content-type": "application/json" } })); vi.stubGlobal("fetch", upstream); });

  it("adds the client's token and forwards to the portal API only", async () => {
    expect((await call("POST", "milestones/abc/approve", { headers: csrf, body: '{"comment":"ok"}' })).status).toBe(200);
    expect(upstream.mock.calls[0][0]).toBe("http://localhost:8080/api/v1/portal/milestones/abc/approve");
    expect(upstream.mock.calls[0][1].headers.Authorization).toBe("Bearer client-tok");
    expect(upstream.mock.calls[0][1].body).toBe('{"comment":"ok"}');
  });
  it("needs a sign-in for everything except the invitation preview", async () => {
    state.token = undefined;
    expect((await call("POST", "milestones/abc/approve", { headers: csrf, body: "{}" })).status).toBe(401);
    expect((await call("POST", "invitations/accept", { headers: csrf, body: "{}" })).status).toBe(401);
    expect((await call("GET", "projects")).status).toBe(401);
    expect(upstream).not.toHaveBeenCalled();
    expect((await call("POST", "invitations/preview", { headers: csrf, body: '{"token":"x"}' })).status).toBe(200);
    expect(upstream.mock.calls[0][1].headers.Authorization).toBeUndefined();
  });
  it("only reaches the client portal paths, and never the staff API or anything odd", async () => {
    for (const path of ["admin/leads", "../admin", "milestones/../../admin", "x", "milestones/a%2Fb", "dev/portal-login", "milestones/."]) {
      expect((await call("POST", path, { headers: csrf, body: "{}" })).status, path).toBe(404);
    }
    expect(upstream).not.toHaveBeenCalled();
  });
  it("blocks cross-site and header-less writes", async () => {
    expect((await call("POST", "milestones/abc/approve", { headers: { "content-type": "application/json" }, body: "{}" })).status).toBe(403);
    expect((await call("POST", "milestones/abc/approve", { headers: { ...csrf, origin: "http://evil.test" }, body: "{}" })).status).toBe(403);
    expect((await call("POST", "milestones/abc/approve", { headers: { ...csrf, "x-requested-with": "pm-admin" }, body: "{}" })).status).toBe(403); // the admin header is not the portal's
    expect(upstream).not.toHaveBeenCalled();
  });
  it("refuses an oversized body", async () => {
    expect((await call("POST", "milestones/abc/approve", { headers: csrf, body: JSON.stringify({ comment: "x".repeat(20000) }) })).status).toBe(413);
  });
  it("passes the API's answer through, never cached, and reports an unreachable API plainly", async () => {
    upstream.mockResolvedValueOnce(new Response(JSON.stringify({ error: { code: "forbidden", message: "Only an approver can approve." } }), { status: 403, headers: { "content-type": "application/json" } }));
    const res = await call("POST", "milestones/abc/approve", { headers: csrf, body: "{}" });
    expect(res.status).toBe(403);
    expect(res.headers.get("cache-control")).toBe("no-store");
    expect((await res.json()).error.message).toBe("Only an approver can approve.");
    upstream.mockRejectedValueOnce(new Error("down"));
    expect((await call("POST", "milestones/abc/approve", { headers: csrf, body: "{}" })).status).toBe(503);
  });
});
