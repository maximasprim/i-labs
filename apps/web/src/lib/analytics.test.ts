// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { EVENTS, sanitize, track } from "./analytics";
import { optOutSignal, readConsent, writeConsent } from "./consent";

const plausible = vi.fn();
const setSignal = (v: Record<string, unknown>) => { for (const [k, val] of Object.entries(v)) Object.defineProperty(navigator, k, { value: val, configurable: true }); };
beforeEach(() => { localStorage.clear(); plausible.mockReset(); (window as unknown as { plausible?: unknown }).plausible = plausible; setSignal({ doNotTrack: null, globalPrivacyControl: undefined }); });
afterEach(() => { delete (window as unknown as { plausible?: unknown }).plausible; });

describe("consent", () => {
  it("is unset until the visitor chooses, and remembers the choice", () => {
    expect(readConsent()).toBe("unset");
    writeConsent("granted"); expect(readConsent()).toBe("granted");
    writeConsent("denied"); expect(readConsent()).toBe("denied");
  });
  it("treats Global Privacy Control and Do Not Track as a refusal, even after the visitor said yes", () => {
    writeConsent("granted");
    setSignal({ globalPrivacyControl: true }); expect(optOutSignal()).toBe(true); expect(readConsent()).toBe("denied");
    setSignal({ globalPrivacyControl: undefined, doNotTrack: "1" }); expect(readConsent()).toBe("denied");
  });
  it("behaves as not agreed when browser storage is blocked", () => {
    const get = vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => { throw new Error("blocked"); });
    expect(readConsent()).toBe("unset");
    get.mockRestore();
  });
});

describe("track", () => {
  it("sends nothing until the visitor has agreed", () => {
    track("cta_click", { location: "hero" });
    writeConsent("denied"); track("cta_click", { location: "hero" });
    expect(plausible).not.toHaveBeenCalled();
  });
  it("sends the event once the visitor has agreed", () => {
    writeConsent("granted");
    track("cta_click", { location: "hero" });
    expect(plausible).toHaveBeenCalledWith("cta_click", { props: { location: "hero" } });
    track("project_form_start");
    expect(plausible).toHaveBeenLastCalledWith("project_form_start", undefined);
  });
  it("sends nothing when a do-not-track signal is present, or when no analytics script is running", () => {
    writeConsent("granted");
    setSignal({ doNotTrack: "1" }); track("cta_click"); expect(plausible).not.toHaveBeenCalled();
    setSignal({ doNotTrack: null }); delete (window as unknown as { plausible?: unknown }).plausible;
    expect(() => track("cta_click")).not.toThrow();
  });
  it("never lets a failing analytics script break the page", () => {
    writeConsent("granted"); plausible.mockImplementation(() => { throw new Error("boom"); });
    expect(() => track("cta_click")).not.toThrow();
  });
  it("drops events that are not on the list", () => {
    writeConsent("granted");
    track("form_contents" as never, { slug: "x" }); track("" as never);
    expect(plausible).not.toHaveBeenCalled();
    expect(EVENTS).toHaveLength(7);
  });
});

describe("what an event may carry", () => {
  it("keeps short slug-like labels only", () => {
    expect(sanitize({ location: "nav-mobile", slug: "ai-ml" })).toEqual({ location: "nav-mobile", slug: "ai-ml" });
  });
  it("drops email addresses, free text, long values, non-strings and unknown keys", () => {
    expect(sanitize({ slug: "amina@example.com" })).toBeUndefined();
    expect(sanitize({ location: "x".repeat(61) })).toBeUndefined();
    expect(sanitize({ location: "<script>alert(1)</script>" })).toBeUndefined();
    expect(sanitize({ slug: 42, location: { a: 1 } })).toBeUndefined();
    expect(sanitize({ email: "a@b.co", name: "Amina", message: "We need a portal", slug: "ok" })).toEqual({ slug: "ok" });
    expect(sanitize(undefined)).toBeUndefined();
  });
});
