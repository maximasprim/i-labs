import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { GET } from "./route";

const ID = "0f8e1a2b-3c4d-4e5f-8a9b-0c1d2e3f4a5b";
const PNG = new Uint8Array([0x89, 0x50, 0x4e, 0x47, 1, 2, 3]);
const upstream = vi.fn();
beforeEach(() => {
  upstream.mockReset().mockResolvedValue(new Response(PNG, { status: 200, headers: { "content-type": "image/png", "content-length": "7", etag: '"abc123"', "cache-control": "public, max-age=1" } }));
  vi.stubGlobal("fetch", upstream);
  vi.stubEnv("API_BASE_URL", "http://api.internal:8080");
});
afterEach(() => { vi.unstubAllGlobals(); vi.unstubAllEnvs(); });

const get = (id: string, headers: Record<string, string> = {}) => GET(new Request(`http://site.test/media/${id}`, { headers }), { params: Promise.resolve({ id }) });

describe("published pictures", () => {
  it("serves the picture with a year of caching, at the edge too, and no guessing of types", async () => {
    const res = await get(ID);
    expect(res.status).toBe(200);
    expect(new Uint8Array(await res.arrayBuffer())).toEqual(PNG);
    expect(res.headers.get("content-type")).toBe("image/png");
    expect(res.headers.get("content-length")).toBe("7");
    expect(res.headers.get("etag")).toBe('"abc123"');
    expect(res.headers.get("x-content-type-options")).toBe("nosniff");
    const cc = res.headers.get("cache-control")!;
    expect(cc).toContain("max-age=31536000");
    expect(cc).toContain("s-maxage=31536000");
    expect(cc).toContain("immutable");
    expect(upstream.mock.calls[0][0]).toBe(`http://api.internal:8080/api/v1/media/${ID}`);
  });

  it("passes a conditional request on, and answers 304 with no body", async () => {
    upstream.mockResolvedValue(new Response(null, { status: 304, headers: { etag: '"abc123"' } }));
    const res = await get(ID, { "if-none-match": '"abc123"' });
    expect(upstream.mock.calls[0][1].headers["If-None-Match"]).toBe('"abc123"');
    expect(res.status).toBe(304);
    expect(await res.text()).toBe("");
    expect(res.headers.get("etag")).toBe('"abc123"');
    expect(res.headers.get("cache-control")).toContain("immutable");
  });

  it.each(["x", "not-an-id", ID.toUpperCase(), `${ID}/extra`, `..%2f..%2fetc%2fpasswd`, "../x", `${ID}.png`, "", "0f8e1a2b-3c4d-4e5f-8a9b-0c1d2e3f4a5"])("refuses the address %j without asking the API", async (id) => {
    const res = await get(id);
    expect(res.status).toBe(404);
    expect(res.headers.get("cache-control")).toBe("no-store");
    expect(upstream).not.toHaveBeenCalled();
  });

  it("does not send the visitor's cookies or any credentials upstream", async () => {
    await get(ID, { cookie: "pm_session=secret", authorization: "Bearer secret" });
    expect(JSON.stringify(upstream.mock.calls[0][1])).not.toMatch(/secret|cookie|authorization/i);
  });

  it("says not found without caching it when there is no such picture", async () => {
    upstream.mockResolvedValue(new Response("nope", { status: 404 }));
    const res = await get(ID);
    expect(res.status).toBe(404);
    expect(res.headers.get("cache-control")).toBe("no-store");
    expect(res.headers.get("etag")).toBeNull();
  });

  it.each([["the API errors", () => upstream.mockResolvedValue(new Response("boom: pq connection refused", { status: 500 })), 502], ["the API is unreachable", () => upstream.mockRejectedValue(new Error("ECONNREFUSED 10.0.0.5")), 503]])("gives a plain, uncached answer when %s", async (_n, arrange, status) => {
    (arrange as () => void)();
    const res = await get(ID);
    expect(res.status).toBe(status);
    expect(res.headers.get("cache-control")).toBe("no-store");
    expect(await res.text()).not.toMatch(/pq|ECONNREFUSED|10\.0/);
  });
});
