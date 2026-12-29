import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const state = vi.hoisted(() => ({ token: "tok-123" as string | undefined }));
vi.mock("next/headers", () => ({ cookies: () => ({ get: (n: string) => (n === "pm_session" && state.token ? { value: state.token } : undefined) }) }));
vi.mock("next/cache", () => ({ revalidateTag: vi.fn() }));

import { GET, POST } from "./route";

const upstream = vi.fn();
const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status, headers: { "content-type": "application/json" } });
beforeEach(() => {
  state.token = "tok-123";
  upstream.mockReset().mockResolvedValue(json(201, { data: { id: "x" } }));
  vi.stubGlobal("fetch", upstream);
  vi.stubEnv("API_BASE_URL", "http://api.internal:8080");
});
afterEach(() => { vi.unstubAllGlobals(); vi.unstubAllEnvs(); });

const safe = { "x-requested-with": "pm-admin", origin: "http://site.test", host: "site.test" };
function form(file = new File([new Uint8Array([1, 2, 3, 4])], "pic.png", { type: "image/png" })) {
  const f = new FormData(); f.append("alt", "A description"); f.append("file", file); return f;
}
const post = (body: BodyInit | null, headers: Record<string, string> = safe) => POST(new Request("http://site.test/api/admin/media", { method: "POST", headers, body }));

describe("adding a picture through the website", () => {
  it("forwards the form exactly as sent, with the person's session and the form's own boundary", async () => {
    const res = await post(form());
    expect(res.status).toBe(201);
    expect((await res.json()).data.id).toBe("x");
    const [url, init] = upstream.mock.calls[0];
    expect(url).toBe("http://api.internal:8080/api/v1/admin/media");
    expect(init.method).toBe("POST");
    expect(init.headers.Authorization).toBe("Bearer tok-123");
    expect(init.headers["Content-Type"]).toMatch(/^multipart\/form-data; boundary=/);
    const echoed = await new Response(init.body, { headers: { "content-type": init.headers["Content-Type"] } }).formData();
    expect(echoed.get("alt")).toBe("A description");
    expect([...new Uint8Array(await (echoed.get("file") as File).arrayBuffer())]).toEqual([1, 2, 3, 4]);
  });

  it.each([
    ["no anti-forgery header", { origin: "http://site.test", host: "site.test" }],
    ["another site as the origin", { ...safe, origin: "https://evil.example" }],
    ["no origin and no header", { host: "site.test" }],
  ])("blocks a write with %s, without calling the API", async (_n, headers) => {
    const res = await post(form(), headers as Record<string, string>);
    expect(res.status).toBe(403);
    expect(upstream).not.toHaveBeenCalled();
  });

  it("asks a signed-out person to sign in", async () => {
    state.token = undefined;
    expect((await post(form())).status).toBe(401);
    expect(upstream).not.toHaveBeenCalled();
  });

  it("refuses anything that is not a multipart form", async () => {
    expect((await post("{}", { ...safe, "content-type": "application/json" })).status).toBe(400);
    expect(upstream).not.toHaveBeenCalled();
  });

  it("refuses a declared size over the ceiling, and stops reading a body that grows past it", async () => {
    expect((await post(form(), { ...safe, "content-length": String(20 * 1024 * 1024) })).status).toBe(413);
    let produced = 0;
    const stream = new ReadableStream<Uint8Array>({ pull(c) { if (produced >= 40) return c.close(); produced++; c.enqueue(new Uint8Array(1024 * 1024)); } });
    const res = await POST(new Request("http://site.test/api/admin/media", { method: "POST", headers: { ...safe, "content-type": "multipart/form-data; boundary=x" }, body: stream, duplex: "half" } as RequestInit));
    expect(res.status).toBe(413);
    expect(produced).toBeLessThan(40);
    expect(upstream).not.toHaveBeenCalled();
  });

  it.each([[403], [413], [422], [503]])("passes the API's %i answer through", async (status) => {
    const body = { error: { code: "c", message: "m" } };
    upstream.mockResolvedValue(json(status, body));
    const res = await post(form());
    expect(res.status).toBe(status);
    expect(await res.json()).toEqual(body);
  });

  it("sends an expired session back to sign in", async () => {
    upstream.mockResolvedValue(json(401, { error: { code: "unauthorized", message: "x" } }));
    expect((await post(form())).status).toBe(401);
  });

  it("answers plainly when the API is down or replies with something that is not JSON", async () => {
    upstream.mockRejectedValue(new Error("ECONNREFUSED 10.0.0.5"));
    let res = await post(form());
    expect(res.status).toBe(503);
    expect(JSON.stringify(await res.json())).not.toMatch(/ECONNREFUSED|10\.0/);
    upstream.mockResolvedValue(new Response("<html>bad gateway</html>", { status: 502 }));
    res = await post(form());
    expect(res.status).toBe(502);
    expect(JSON.stringify(await res.json())).not.toMatch(/html|gateway/i);
  });

  it("lists pictures through the ordinary pass-through, with the query string", async () => {
    upstream.mockResolvedValue(json(200, { data: [], meta: { page: 1, pageSize: 20, total: 0 } }));
    const res = await GET(new Request("http://site.test/api/admin/media?q=team&page=2", { headers: { host: "site.test" } }));
    expect(res.status).toBe(200);
    expect(upstream.mock.calls[0][0]).toBe("http://api.internal:8080/api/v1/admin/media?q=team&page=2");
    expect(upstream.mock.calls[0][1].headers.Authorization).toBe("Bearer tok-123");
  });
});
