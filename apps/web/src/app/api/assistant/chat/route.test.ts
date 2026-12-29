import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { POST } from "./route";

const upstream = vi.fn();
beforeEach(() => { upstream.mockReset(); vi.stubGlobal("fetch", upstream); });
afterEach(() => vi.unstubAllGlobals());

const call = (body: unknown, headers: Record<string, string> = {}) =>
  POST(new Request("http://site.test/api/assistant/chat", { method: "POST", headers: { "content-type": "application/json", ...headers }, body: typeof body === "string" ? body : JSON.stringify(body) }));
const ok = (data: unknown, status = 200) => new Response(JSON.stringify({ data }), { status });

describe("assistant chat proxy", () => {
  it("forwards a valid message with the visitor address and returns the reply", async () => {
    upstream.mockResolvedValue(ok({ reply: "Hello", mode: "ai" }));
    const res = await call({ message: "  We need a portal  ", sessionId: "abc" }, { "x-forwarded-for": "203.0.113.7" });
    expect(res.status).toBe(200);
    expect((await res.json()).data.reply).toBe("Hello");
    const [url, init] = upstream.mock.calls[0];
    expect(url).toBe("http://localhost:8080/api/v1/assistant/chat");
    expect(init.headers["X-Forwarded-For"]).toBe("203.0.113.7");
    expect(JSON.parse(init.body)).toEqual({ message: "We need a portal", sessionId: "abc" });
  });
  it.each([["empty", { message: "   " }], ["too long", { message: "x".repeat(1001) }], ["missing", {}], ["not json", "nope"],
    ["extra fields (visitors cannot choose a provider)", { message: "hi", provider: "openai" }], ["wrong type", { message: 5 }]])("rejects %s without calling the API", async (_n, body) => {
    expect((await call(body)).status).toBe(422);
    expect(upstream).not.toHaveBeenCalled();
  });
  it("passes the API's status through (rate limit)", async () => {
    upstream.mockResolvedValue(new Response(JSON.stringify({ error: { code: "rate_limited" } }), { status: 429 }));
    expect((await call({ message: "hi" })).status).toBe(429);
  });
  it("answers 503 when the API is unreachable or returns junk, never leaking details", async () => {
    upstream.mockRejectedValue(new Error("connect ECONNREFUSED 10.0.0.9:8080"));
    let res = await call({ message: "hi" });
    expect(res.status).toBe(503);
    expect(JSON.stringify(await res.json())).not.toContain("10.0.0.9");
    upstream.mockResolvedValue(new Response("<html>oops</html>", { status: 200 }));
    expect((await call({ message: "hi" })).status).toBe(503);
  });
});
