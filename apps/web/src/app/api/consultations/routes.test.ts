import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { GET as config } from "./config/route";
import { GET as slots } from "./slots/route";
import { POST as book } from "./route";

const upstream = vi.fn();
beforeEach(() => { upstream.mockReset(); vi.stubGlobal("fetch", upstream); });
afterEach(() => vi.unstubAllGlobals());
const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status });

describe("consultation config route", () => {
  it("reports open booking", async () => {
    upstream.mockResolvedValue(json({ data: { enabled: true, businessTimezone: "Africa/Nairobi", slotMinutes: 30, maxDaysAhead: 30 } }));
    expect((await (await config()).json()).data).toEqual({ enabled: true, businessTimezone: "Africa/Nairobi", slotMinutes: 30, maxDaysAhead: 30 });
  });
  it.each([["disabled", json({ data: { enabled: false } })], ["server error", json({}, 500)], ["junk", new Response("<html>")], ["unreachable", new Error("down")], ["truthy but not true", json({ data: { enabled: "yes" } })]])("is closed when %s", async (_n, v) => {
    if (v instanceof Error) upstream.mockRejectedValue(v); else upstream.mockResolvedValue(v);
    const res = await config();
    expect(res.status).toBe(200);
    expect((await res.json()).data.enabled).toBe(false);
  });
});

describe("consultation slots route", () => {
  const call = (qs: string) => slots(new Request(`http://site.test/api/consultations/slots?${qs}`));
  it("forwards valid dates", async () => {
    upstream.mockResolvedValue(json({ data: { slots: [] } }));
    expect((await call("from=2026-10-19&to=2026-10-25")).status).toBe(200);
    expect(upstream.mock.calls[0][0]).toBe("http://localhost:8080/api/v1/consultations/slots?from=2026-10-19&to=2026-10-25");
  });
  it.each(["from=19-10-2026", "to=tomorrow", "from=2026-10-19%26x%3D1", "from=%27%3Bdrop"])("rejects %s without calling the API", async (qs) => {
    expect((await call(qs)).status).toBe(422);
    expect(upstream).not.toHaveBeenCalled();
  });
  it("answers 503 without details when the API is down", async () => {
    upstream.mockRejectedValue(new Error("connect ECONNREFUSED 10.0.0.9"));
    const res = await call("");
    expect(res.status).toBe(503);
    expect(JSON.stringify(await res.json())).not.toContain("10.0.0.9");
  });
});

describe("book route", () => {
  const valid = { fullName: "Amina Otieno", email: "amina@example.com", topic: "A portal", startsAt: "2026-10-19T06:00:00Z", timezone: "Africa/Nairobi", consent: true };
  const call = (body: unknown, h: Record<string, string> = {}) => book(new Request("http://site.test/api/consultations", { method: "POST", headers: { "content-type": "application/json", ...h }, body: typeof body === "string" ? body : JSON.stringify(body) }));
  it("forwards a valid booking with the visitor address", async () => {
    upstream.mockResolvedValue(json({ data: { reference: "PC-1" } }, 201));
    const res = await call(valid, { "x-forwarded-for": "203.0.113.7" });
    expect(res.status).toBe(201);
    expect(upstream.mock.calls[0][1].headers["X-Forwarded-For"]).toBe("203.0.113.7");
    expect(JSON.parse(upstream.mock.calls[0][1].body)).toMatchObject({ startsAt: "2026-10-19T06:00:00Z", consent: true });
  });
  it.each([["no consent", { ...valid, consent: false }], ["bad email", { ...valid, email: "nope" }], ["bad time", { ...valid, startsAt: "tomorrow" }], ["no zone", { ...valid, timezone: "" }],
    ["filled honeypot", { ...valid, website: "x" }], ["extra field", { ...valid, provider: "x" }], ["long topic", { ...valid, topic: "x".repeat(501) }], ["not json", "nope"]])("rejects %s without calling the API", async (_n, body) => {
    expect((await call(body)).status).toBe(422);
    expect(upstream).not.toHaveBeenCalled();
  });
  it("passes a conflict through and hides an outage", async () => {
    upstream.mockResolvedValue(json({ error: { code: "slot_unavailable" } }, 409));
    expect((await call(valid)).status).toBe(409);
    upstream.mockRejectedValue(new Error("down"));
    expect((await call(valid)).status).toBe(503);
  });
});
