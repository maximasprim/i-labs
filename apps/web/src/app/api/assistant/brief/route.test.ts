import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { POST } from "./route";

const upstream = vi.fn();
beforeEach(() => { upstream.mockReset(); vi.stubGlobal("fetch", upstream); });
afterEach(() => vi.unstubAllGlobals());
const sid = "abcdefghijklmnopqrstuvwxyz012345";
const call = (body: unknown, h: Record<string, string> = {}) => POST(new Request("http://site.test/api/assistant/brief", { method: "POST", headers: { "content-type": "application/json", ...h }, body: typeof body === "string" ? body : JSON.stringify(body) }));

describe("assistant brief proxy", () => {
  it("forwards a valid session id with the visitor address", async () => {
    upstream.mockResolvedValue(new Response(JSON.stringify({ data: { brief: {} } }), { status: 200 }));
    const res = await call({ sessionId: sid }, { "x-forwarded-for": "203.0.113.9" });
    expect(res.status).toBe(200);
    expect(upstream.mock.calls[0][0]).toBe("http://localhost:8080/api/v1/assistant/brief");
    expect(upstream.mock.calls[0][1].headers["X-Forwarded-For"]).toBe("203.0.113.9");
    expect(JSON.parse(upstream.mock.calls[0][1].body)).toEqual({ sessionId: sid });
  });
  it.each([["missing", {}], ["short", { sessionId: "abc" }], ["forged", { sessionId: "../../../../etc/passwd/xxxxxxxxxx" }], ["extra field", { sessionId: sid, provider: "openai" }], ["not json", "nope"]])("rejects %s without calling the API", async (_n, body) => {
    expect((await call(body)).status).toBe(422);
    expect(upstream).not.toHaveBeenCalled();
  });
  it("passes through 404 and answers 503 without leaking when the API is down", async () => {
    upstream.mockResolvedValue(new Response(JSON.stringify({ error: { code: "session_expired" } }), { status: 404 }));
    expect((await call({ sessionId: sid })).status).toBe(404);
    upstream.mockRejectedValue(new Error("connect ECONNREFUSED 10.1.2.3"));
    const res = await call({ sessionId: sid });
    expect(res.status).toBe(503);
    expect(JSON.stringify(await res.json())).not.toContain("10.1.2.3");
  });
});
