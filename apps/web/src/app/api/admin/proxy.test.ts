import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const state = vi.hoisted(() => ({ token: "tok-123" as string | undefined }));
const { revalidateTag } = vi.hoisted(() => ({ revalidateTag: vi.fn() }));
vi.mock("next/headers", () => ({ cookies: () => ({ get: (n: string) => (n === "pm_session" && state.token ? { value: state.token } : undefined) }) }));
vi.mock("next/cache", () => ({ revalidateTag }));

import { DELETE, GET, PATCH, POST, PUT } from "./[...path]/route";

const upstream = vi.fn();
beforeEach(() => {
  state.token = "tok-123";
  upstream.mockReset().mockResolvedValue(new Response(JSON.stringify({ data: { ok: true } }), { status: 200, headers: { "content-type": "application/json" } }));
  vi.stubGlobal("fetch", upstream);
  revalidateTag.mockClear();
});
afterEach(() => vi.unstubAllGlobals());

const call = (method: string, path: string, init: { headers?: Record<string, string>; body?: string } = {}) => {
  const fn = ({ GET, PUT, PATCH, DELETE } as Record<string, typeof GET>)[method] ?? POST;
  return fn(new Request(`http://site.test/api/admin/${path}`, { method, headers: { host: "site.test", ...init.headers }, body: init.body }), { params: Promise.resolve({ path: path.split("?")[0].split("/") }) });
};
const csrf = { "x-requested-with": "pm-admin", origin: "http://site.test", "content-type": "application/json" };

describe("admin proxy: company and notification settings", () => {
  it("forwards both settings routes, reads and writes", async () => {
    for (const path of ["settings/company", "settings/notifications"]) {
      upstream.mockClear();
      expect((await call("GET", path)).status).toBe(200);
      expect((await call("PUT", path, { headers: csrf, body: "{}" })).status).toBe(200);
      expect(upstream.mock.calls.map((c) => c[0])).toEqual([`http://localhost:8080/api/v1/admin/${path}`, `http://localhost:8080/api/v1/admin/${path}`]);
    }
  });
  it("refuses a settings change without the anti-forgery header, and from another origin", async () => {
    expect((await call("PUT", "settings/company", { headers: { "content-type": "application/json" }, body: "{}" })).status).toBe(403);
    expect((await call("PUT", "settings/notifications", { headers: { ...csrf, origin: "http://evil.test" }, body: "{}" })).status).toBe(403);
    expect(upstream).not.toHaveBeenCalled();
  });
  it("refreshes the public site after a settings change, so the footer follows at once, but not after a refused one", async () => {
    await call("PUT", "settings/company", { headers: csrf, body: "{}" });
    expect(revalidateTag).toHaveBeenCalledWith("content");
    revalidateTag.mockClear();
    upstream.mockResolvedValueOnce(new Response(JSON.stringify({ error: { code: "validation_failed" } }), { status: 422 }));
    await call("PUT", "settings/company", { headers: csrf, body: "{}" });
    await call("GET", "settings/company");
    expect(revalidateTag).not.toHaveBeenCalled();
  });
});

describe("admin proxy: client portal administration", () => {
  it("forwards every method the portal screens use, including DELETE", async () => {
    for (const [method, path] of [["GET", "portal/organizations"], ["POST", "portal/organizations"], ["PATCH", "portal/members/abc"], ["DELETE", "portal/invitations/abc"], ["POST", "portal/projects/abc/milestones"], ["PATCH", "portal/updates/abc"], ["DELETE", "portal/milestones/abc"]]) {
      upstream.mockClear();
      const res = await call(method, path, { headers: csrf, body: method === "GET" || method === "DELETE" ? undefined : "{}" });
      expect(res.status, `${method} ${path}`).toBe(200);
      expect(upstream.mock.calls[0][0]).toBe(`http://localhost:8080/api/v1/admin/${path}`);
      expect(upstream.mock.calls[0][1].method).toBe(method);
    }
  });
  it("refuses a write without the anti-forgery header or from another origin, for every write method", async () => {
    for (const method of ["POST", "PATCH", "DELETE"]) {
      expect((await call(method, "portal/members/abc", { headers: { "content-type": "application/json" }, body: method === "DELETE" ? undefined : "{}" })).status, method).toBe(403);
      expect((await call(method, "portal/members/abc", { headers: { ...csrf, origin: "http://evil.test" }, body: method === "DELETE" ? undefined : "{}" })).status, method).toBe(403);
    }
    expect(upstream).not.toHaveBeenCalled();
  });
  it("does not refresh the public website for portal changes (it is private)", async () => {
    await call("PATCH", "portal/members/abc", { headers: csrf, body: "{}" });
    expect(revalidateTag).not.toHaveBeenCalled();
  });
});

describe("admin proxy: routing", () => {
  it.each(["secrets", "me/../../x", "leads/..", "leads/%2e%2e", "leads/a b", "../leads", ""])("rejects path %s", async (p) => {
    const res = await call("GET", p === "" ? "x" : p).catch(() => null);
    if (res) expect(res.status).toBe(404);
    expect(upstream).not.toHaveBeenCalled();
  });
  it("forwards allowed paths with the bearer token and query string", async () => {
    const res = await call("GET", "leads?status=new&page=2");
    expect(res.status).toBe(200);
    const [url, init] = upstream.mock.calls[0];
    expect(url).toBe("http://localhost:8080/api/v1/admin/leads?status=new&page=2");
    expect(init.headers.Authorization).toBe("Bearer tok-123");
  });
  it("forwards the saved-conversation routes, including the erase action", async () => {
    expect((await call("GET", "conversations?escalated=true")).status).toBe(200);
    expect(upstream.mock.calls[0][0]).toBe("http://localhost:8080/api/v1/admin/conversations?escalated=true");
    expect((await call("POST", "conversations/11111111-2222-3333-4444-555555555555/erase", { headers: csrf, body: "{}" })).status).toBe(200);
    expect(upstream.mock.calls[1][0]).toBe("http://localhost:8080/api/v1/admin/conversations/11111111-2222-3333-4444-555555555555/erase");
  });
  it("forwards attached-file downloads and erasures, and makes the browser treat a file as a plain download", async () => {
    const id = "11111111-2222-3333-4444-555555555555";
    upstream.mockResolvedValueOnce(new Response("%PDF-1.4", { status: 200, headers: { "content-type": "application/pdf", "content-disposition": 'attachment; filename="brief.pdf"' } }));
    const dl = await call("GET", `uploads/${id}/download`);
    expect(upstream.mock.calls[0][0]).toBe(`http://localhost:8080/api/v1/admin/uploads/${id}/download`);
    expect(dl.status).toBe(200);
    expect(dl.headers.get("content-type")).toBe("application/pdf");
    expect(dl.headers.get("content-disposition")).toMatch(/^attachment/);
    expect(dl.headers.get("x-content-type-options")).toBe("nosniff");
    expect(dl.headers.get("content-security-policy")).toContain("sandbox");
    expect(dl.headers.get("cache-control")).toBe("no-store");
    expect(await dl.text()).toBe("%PDF-1.4");
    expect((await call("POST", `uploads/${id}/erase`, { headers: csrf, body: "{}" })).status).toBe(200);
    expect(upstream.mock.calls[1][0]).toBe(`http://localhost:8080/api/v1/admin/uploads/${id}/erase`);
    expect((await call("POST", `uploads/${id}/erase`, { body: "{}" })).status).toBe(403); // no anti-forgery header
    expect(upstream).toHaveBeenCalledTimes(2);
  });
  it("forwards the services, industries, questions and technology routes, reads and writes", async () => {
    for (const [i, name] of ["services", "industries", "faqs", "technologies"].entries()) {
      expect((await call("GET", `${name}?q=x`)).status, name).toBe(200);
      expect(upstream.mock.calls[i * 2][0]).toBe(`http://localhost:8080/api/v1/admin/${name}?q=x`);
      expect((await call("PUT", `${name}/11111111-2222-3333-4444-555555555555`, { headers: csrf, body: "{}" })).status, name).toBe(200);
      expect(upstream.mock.calls[i * 2 + 1][0]).toBe(`http://localhost:8080/api/v1/admin/${name}/11111111-2222-3333-4444-555555555555`);
    }
  });
  it.each(["services", "industries", "faqs", "technologies"])("a saved change to %s refreshes the public site at once, and a read or a failed save does not", async (name) => {
    expect((await call("POST", name, { headers: csrf, body: "{}" })).status).toBe(200);
    expect(revalidateTag).toHaveBeenCalledWith("content");
    revalidateTag.mockClear();
    await call("GET", name);
    expect(revalidateTag).not.toHaveBeenCalled();
    upstream.mockResolvedValue(new Response(JSON.stringify({ error: { code: "validation_failed", message: "x" } }), { status: 422, headers: { "content-type": "application/json" } }));
    await call("POST", name, { headers: csrf, body: "{}" });
    expect(revalidateTag).not.toHaveBeenCalled();
  });
  it("refuses a change to the new content routes without the anti-forgery header", async () => {
    const res = await call("POST", "services", { headers: { origin: "http://site.test" }, body: "{}" });
    expect(res.status).toBeGreaterThanOrEqual(400);
    expect(upstream).not.toHaveBeenCalled();
  });
  it("refuses the erase action without the CSRF header", async () => {
    const res = await call("POST", "conversations/11111111-2222-3333-4444-555555555555/erase", { headers: { origin: "http://site.test" }, body: "{}" });
    expect(res.status).toBeGreaterThanOrEqual(400);
    expect(upstream).not.toHaveBeenCalled();
  });
  it("answers 401 without a session and never calls the API", async () => {
    state.token = undefined;
    expect((await call("GET", "leads")).status).toBe(401);
    expect(upstream).not.toHaveBeenCalled();
  });
  it("never leaks the token back to the browser", async () => {
    const res = await call("GET", "me");
    expect(await res.text()).not.toContain("tok-123");
    expect([...res.headers.values()].join(" ")).not.toContain("tok-123");
  });
});

describe("admin proxy: CSRF", () => {
  const body = JSON.stringify({ status: "won" });
  it("blocks writes without the custom header", async () => {
    expect((await call("POST", "leads/abc", { headers: { origin: "http://site.test" }, body })).status).toBe(403);
  });
  it("blocks writes from another origin even with the header", async () => {
    expect((await call("POST", "leads/abc", { headers: { ...csrf, origin: "http://evil.test" }, body })).status).toBe(403);
  });
  it("allows same-origin writes with the header", async () => {
    expect((await call("POST", "leads/abc", { headers: csrf, body })).status).toBe(200);
    expect(upstream.mock.calls[0][1].method).toBe("POST");
  });
  it("rejects oversized bodies", async () => {
    expect((await call("POST", "articles", { headers: csrf, body: "x".repeat(300 * 1024) })).status).toBe(413);
  });
});

describe("admin proxy: publishing and errors", () => {
  it("refreshes the public site after content writes only", async () => {
    await call("POST", "articles", { headers: csrf, body: "{}" });
    expect(revalidateTag).toHaveBeenCalledWith("content");
    revalidateTag.mockClear();
    await call("POST", "leads/abc/notes", { headers: csrf, body: "{}" });
    await call("GET", "articles");
    expect(revalidateTag).not.toHaveBeenCalled();
  });
  it("does not refresh when the API rejected the write", async () => {
    upstream.mockResolvedValue(new Response("{}", { status: 422 }));
    const res = await call("POST", "articles", { headers: csrf, body: "{}" });
    expect(res.status).toBe(422);
    expect(revalidateTag).not.toHaveBeenCalled();
  });
  it("passes CSV download headers through", async () => {
    upstream.mockResolvedValue(new Response("a,b\n", { status: 200, headers: { "content-type": "text/csv", "content-disposition": 'attachment; filename="leads.csv"' } }));
    const res = await call("GET", "leads/export.csv");
    expect(res.headers.get("content-disposition")).toContain("leads.csv");
    expect(res.headers.get("cache-control")).toBe("no-store");
  });
  it("answers 503 when the API is down", async () => {
    upstream.mockRejectedValue(new Error("down"));
    expect((await call("GET", "leads")).status).toBe(503);
  });
});
