import { describe, expect, it } from "vitest";
import { readAnalytics } from "../../analytics.mjs";

const on = { NEXT_PUBLIC_ANALYTICS_PROVIDER: "plausible", NEXT_PUBLIC_ANALYTICS_DOMAIN: "primus.example" };

describe("analytics settings", () => {
  it("are off by default and for any other provider name", () => {
    expect(readAnalytics({}).enabled).toBe(false);
    for (const p of ["none", "", "google", "ga4", "PLAUSIBLE2"]) expect(readAnalytics({ ...on, NEXT_PUBLIC_ANALYTICS_PROVIDER: p }).enabled, p).toBe(false);
  });
  it("need a real hostname, so a missing or odd domain turns analytics off, never on", () => {
    for (const d of ["", "   ", "localhost", "has space.com", "a/b.com", "https://primus.example", "-bad.com", "x@y.com"]) expect(readAnalytics({ ...on, NEXT_PUBLIC_ANALYTICS_DOMAIN: d }).enabled, d).toBe(false);
  });
  it("use the standard script address unless a self-hosted one is given", () => {
    const a = readAnalytics(on);
    expect(a).toMatchObject({ enabled: true, domain: "primus.example", scriptSrc: "https://plausible.io/js/script.js", origin: "https://plausible.io" });
    const b = readAnalytics({ ...on, NEXT_PUBLIC_ANALYTICS_SRC: "https://stats.primus.example/js/script.js" });
    expect(b).toMatchObject({ enabled: true, origin: "https://stats.primus.example" });
  });
  it("refuse any script address that is not plain https, rather than widening the security policy for it", () => {
    for (const s of ["http://stats.example/s.js", "javascript:alert(1)", "data:text/javascript,1", "//stats.example/s.js", "ftp://x.example/s.js", "https://user:pw@stats.example/s.js", "not a url"]) {
      expect(readAnalytics({ ...on, NEXT_PUBLIC_ANALYTICS_SRC: s }).enabled, s).toBe(false);
    }
  });
});
