import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { GET } from "./route";

const upstream = vi.fn();
beforeEach(() => { upstream.mockReset(); vi.stubGlobal("fetch", upstream); vi.stubEnv("API_BASE_URL", "http://api.internal:8080"); });
afterEach(() => { vi.unstubAllGlobals(); vi.unstubAllEnvs(); });

describe("upload settings proxy", () => {
  it("passes the API's settings on, uncached", async () => {
    const body = { data: { enabled: true, maxBytes: 4194304, maxFiles: 3, accept: [".pdf"], pendingHours: 24 } };
    upstream.mockResolvedValue(new Response(JSON.stringify(body), { status: 200, headers: { "content-type": "application/json" } }));
    const res = await GET();
    expect(await res.json()).toEqual(body);
    expect(res.headers.get("cache-control")).toBe("no-store");
    expect(upstream.mock.calls[0][0]).toBe("http://api.internal:8080/api/v1/uploads/config");
  });
  it.each([
    ["the API is down", () => upstream.mockRejectedValue(new Error("down"))],
    ["the API errors", () => upstream.mockResolvedValue(new Response(JSON.stringify({ error: { code: "x", message: "y" } }), { status: 500 }))],
    ["the API sends something that is not JSON", () => upstream.mockResolvedValue(new Response("nope", { status: 200 }))],
  ])("says attachments are off when %s, so the form keeps working", async (_n, arrange) => {
    arrange();
    const res = await GET();
    expect(res.status).toBe(200);
    expect(await res.json()).toEqual({ data: { enabled: false } });
  });
});
