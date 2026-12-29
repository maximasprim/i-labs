import { afterEach, describe, expect, it, vi } from "vitest";
import { prefillFrom, savePrefill, sendMessage, takePrefill, type ChatMessage } from "./assistant";

afterEach(() => { vi.unstubAllGlobals(); sessionStorage.clear(); });

const m = (role: "user" | "assistant", text: string, id = 1): ChatMessage => ({ id, role, text });

describe("prefill", () => {
  it("carries only the visitor's own words, never the assistant's", () => {
    const out = prefillFrom([m("user", "I need a CRM"), m("assistant", "Great, who will use it? Our team is certified."), m("user", "About 20 staff")]);
    expect(out).toBe("I need a CRM\n\nAbout 20 staff");
    expect(out).not.toContain("certified");
  });
  it("is capped in length", () => expect(prefillFrom([m("user", "x".repeat(5000))]).length).toBe(1500));
  it("is read once and then cleared", () => {
    savePrefill("hello");
    expect(takePrefill()).toBe("hello");
    expect(takePrefill()).toBe("");
  });
  it("survives blocked storage", () => {
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => { throw new Error("blocked"); });
    expect(() => savePrefill("x")).not.toThrow();
    vi.restoreAllMocks();
  });
});

describe("sendMessage", () => {
  const stub = (status: number, body: unknown) => vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: status < 400, status, json: async () => body }));
  it("returns the reply and omits an empty session id", async () => {
    stub(200, { data: { reply: "Hi", sessionId: "s" } });
    const r = await sendMessage("hello", undefined);
    expect(r).toMatchObject({ ok: true });
    expect(JSON.parse((fetch as unknown as { mock: { calls: [string, { body: string }][] } }).mock.calls[0][1].body)).toEqual({ message: "hello" });
  });
  it.each([[429, "rate"], [503, "disabled"], [422, "invalid"], [500, "network"]])("maps HTTP %i to %s", async (status, kind) => {
    stub(status, {});
    expect(await sendMessage("x", undefined)).toEqual({ ok: false, kind });
  });
  it("maps a thrown error to network", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new Error("offline")));
    expect(await sendMessage("x", undefined)).toEqual({ ok: false, kind: "network" });
  });
});
