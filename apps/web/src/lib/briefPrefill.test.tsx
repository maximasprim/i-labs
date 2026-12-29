import { afterEach, describe, expect, it, vi } from "vitest";
import { BRIEF_KEY, requestBrief, sanitizePrefill, saveBriefPrefill, takeBriefPrefill } from "./briefPrefill";

afterEach(() => { vi.unstubAllGlobals(); sessionStorage.clear(); });

const good = { category: "ai", features: ["Chat assistant"], platforms: ["Web"], integrations: ["WhatsApp Business"], objectives: "Answer customer questions.", audience: "Support agents", timeline: "1 to 3 months", budgetRange: "", extra: "" };

describe("sanitizePrefill", () => {
  it("accepts a valid brief unchanged", () => expect(sanitizePrefill(good)).toEqual(good));
  it("drops anything that is not a real builder option", () => {
    const b = sanitizePrefill({ ...good, category: "hacking", features: ["Chat assistant"], platforms: ["Web", "Mainframe"], integrations: ["Nuclear codes"], timeline: "yesterday", budgetRange: "$1 million" })!;
    expect(b.category).toBe("");
    expect(b.features).toEqual([]);
    expect(b).toMatchObject({ platforms: ["Web"], integrations: [], timeline: "", budgetRange: "" });
  });
  it("keeps only features that belong to the chosen category", () => {
    expect(sanitizePrefill({ ...good, category: "store", features: ["Cart and checkout", "Chat assistant"] })!.features).toEqual(["Cart and checkout"]);
  });
  it("removes duplicates", () => expect(sanitizePrefill({ ...good, platforms: ["Web", "Web", "iOS"] })!.platforms).toEqual(["Web", "iOS"]));
  it.each([["not an object", "x"], ["null", null], ["extra keys", { ...good, isAdmin: true }], ["wrong types", { ...good, features: "Chat assistant" }], ["oversized", { ...good, objectives: "x".repeat(2000) }], ["missing keys", { category: "ai" }]])("rejects %s", (_n, v) => {
    expect(sanitizePrefill(v)).toBeNull();
  });
});

describe("browser storage", () => {
  it("is read once and then removed", () => {
    saveBriefPrefill(good);
    expect(takeBriefPrefill()).toEqual(good);
    expect(sessionStorage.getItem(BRIEF_KEY)).toBeNull();
    expect(takeBriefPrefill()).toBeNull();
  });
  it("ignores tampered or malformed storage", () => {
    for (const v of ["{broken", "[]", JSON.stringify({ ...good, category: "<script>" }), "x".repeat(30000)]) {
      sessionStorage.setItem(BRIEF_KEY, v);
      const out = takeBriefPrefill();
      expect(out === null || out.category === "").toBe(true);
    }
  });
  it("survives blocked storage", () => {
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => { throw new Error("blocked"); });
    expect(() => saveBriefPrefill(good)).not.toThrow();
    vi.restoreAllMocks();
  });
});

describe("requestBrief", () => {
  const stub = (status: number, body: unknown) => vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: status < 400, status, json: async () => body }));
  it("returns a validated brief", async () => {
    stub(200, { data: { brief: good, mode: "ai" } });
    expect(await requestBrief("s".repeat(30))).toEqual({ ok: true, brief: good, mode: "ai" });
  });
  it("re-validates what the server sent", async () => {
    stub(200, { data: { brief: { ...good, category: "admin" }, mode: "ai" } });
    const r = await requestBrief("s".repeat(30));
    expect(r.ok && r.brief.category).toBe("");
  });
  it.each([[404, "expired"], [422, "nothing"], [429, "rate"], [503, "unavailable"], [500, "unavailable"]])("maps HTTP %i to %s", async (status, kind) => {
    stub(status, {});
    expect(await requestBrief("s".repeat(30))).toEqual({ ok: false, kind });
  });
  it("treats a malformed success as unavailable", async () => {
    stub(200, { data: { brief: "nope" } });
    expect(await requestBrief("s".repeat(30))).toEqual({ ok: false, kind: "unavailable" });
  });
  it("treats a network failure as unavailable", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new Error("offline")));
    expect(await requestBrief("s".repeat(30))).toEqual({ ok: false, kind: "unavailable" });
  });
});
