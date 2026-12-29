import { afterEach, describe, expect, it, vi } from "vitest";
import { GET } from "./route";

afterEach(() => vi.unstubAllGlobals());
const stub = (v: unknown) => vi.stubGlobal("fetch", vi.fn().mockImplementation(async () => { if (v instanceof Error) throw v; return v; }));

describe("assistant status route", () => {
  it("reports enabled only when the API says so", async () => {
    stub(new Response(JSON.stringify({ data: { enabled: true } })));
    expect((await (await GET()).json()).data.enabled).toBe(true);
  });
  it.each([["disabled", new Response(JSON.stringify({ data: { enabled: false } }))], ["server error", new Response("x", { status: 500 })], ["junk", new Response("<html>")], ["unreachable", new Error("down")], ["truthy but not true", new Response(JSON.stringify({ data: { enabled: "yes" } }))]])("is false when %s", async (_n, v) => {
    stub(v);
    const res = await GET();
    expect(res.status).toBe(200);
    expect((await res.json()).data.enabled).toBe(false);
  });
});

describe("assistant status route: how long chats are saved", () => {
  const read = async () => (await (await GET()).json()).data;
  const answer = (data: unknown) => stub(new Response(JSON.stringify({ data })));

  it("passes on how long chats are saved", async () => {
    answer({ enabled: true, retentionDays: 30 });
    expect(await read()).toEqual({ enabled: true, retentionDays: 30 });
  });
  it("reports 0 days when chats are not saved, or the API is older and does not say", async () => {
    answer({ enabled: true, retentionDays: 0 });
    expect(await read()).toEqual({ enabled: true, retentionDays: 0 });
    answer({ enabled: true });
    expect(await read()).toEqual({ enabled: true, retentionDays: 0 });
  });
  it.each([[-1], [366], [2.5], ["30"], [null], [1e9]])("does not pass on a nonsensical value (%s)", async (v) => {
    answer({ enabled: true, retentionDays: v });
    expect((await read()).retentionDays).toBe(0);
  });
  it("says nothing about saving when the assistant is off", async () => {
    answer({ enabled: false, retentionDays: 30 });
    expect(await read()).toEqual({ enabled: false, retentionDays: 0 });
  });
  it("treats any failure as off", async () => {
    stub(new Error("down"));
    expect(await read()).toEqual({ enabled: false, retentionDays: 0 });
    stub(new Response("x", { status: 500 }));
    expect(await read()).toEqual({ enabled: false, retentionDays: 0 });
  });
});
