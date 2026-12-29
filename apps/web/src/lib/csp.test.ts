import { describe, expect, it } from "vitest";
import { buildCsp, cspHeader } from "../../csp.mjs";

const directive = (csp: string, name: string) => csp.split("; ").find((d) => d.startsWith(name + " "))?.slice(name.length + 1).split(" ") ?? [];

describe("Content Security Policy", () => {
  const prod = buildCsp();
  it("only lets scripts, frames, plugins and form posts come from or go to this site", () => {
    expect(directive(prod, "default-src")).toEqual(["'self'"]);
    expect(directive(prod, "object-src")).toEqual(["'none'"]);
    expect(directive(prod, "base-uri")).toEqual(["'self'"]);
    expect(directive(prod, "form-action")).toEqual(["'self'"]);
    expect(directive(prod, "frame-ancestors")).toEqual(["'none'"]);
    expect(directive(prod, "connect-src")).toEqual(["'self'"]);
  });
  it("allows no script from any other website and no eval in production", () => {
    const scripts = directive(prod, "script-src");
    expect(scripts).toEqual(["'self'", "'unsafe-inline'"]);
    expect(prod).not.toContain("'unsafe-eval'");
    for (const d of prod.split("; ")) {
      if (d.startsWith("script-src") || d.startsWith("default-src") || d.startsWith("connect-src")) expect(d).not.toMatch(/\*|https?:/);
    }
  });
  it("is a single line the browser can parse: every directive is named once", () => {
    const names = prod.split("; ").map((d) => d.split(" ")[0]);
    expect(new Set(names).size).toBe(names.length);
    expect(prod).not.toMatch(/[\n\r]/);
  });
  it("adds eval only for the development server", () => {
    expect(directive(buildCsp({ dev: true }), "script-src")).toContain("'unsafe-eval'");
  });
  it("sends the enforcing header by default", () => {
    expect(cspHeader(undefined)?.key).toBe("Content-Security-Policy");
    expect(cspHeader("enforce")?.key).toBe("Content-Security-Policy");
    expect(cspHeader("")?.key).toBe("Content-Security-Policy");
  });
  it("can be switched to report-only, or off, on purpose", () => {
    expect(cspHeader("report-only")?.key).toBe("Content-Security-Policy-Report-Only");
    expect(cspHeader(" Report-Only ")?.key).toBe("Content-Security-Policy-Report-Only");
    expect(cspHeader("off")).toBeNull();
    expect(cspHeader("OFF")).toBeNull();
  });
  it("a typo never silently turns protection off", () => {
    for (const typo of ["enforced", "on", "true", "of", "disable", "reportonly"]) expect(cspHeader(typo)?.key, typo).toBe("Content-Security-Policy");
  });
});

describe("Content Security Policy with analytics", () => {
  const withA = buildCsp({ analyticsOrigin: "https://plausible.io" });
  it("adds exactly one origin, to script-src and connect-src only", () => {
    expect(directive(withA, "script-src")).toEqual(["'self'", "'unsafe-inline'", "https://plausible.io"]);
    expect(directive(withA, "connect-src")).toEqual(["'self'", "https://plausible.io"]);
    for (const d of ["default-src", "img-src", "font-src", "form-action", "frame-ancestors", "object-src", "base-uri"]) expect(directive(withA, d).join(" "), d).not.toContain("plausible");
  });
  it("is identical to the normal policy when no analytics is configured", () => {
    expect(buildCsp({ analyticsOrigin: "" })).toBe(buildCsp());
    expect(buildCsp()).not.toContain("plausible");
  });
  it("is what the site actually sends when analytics is switched on at build time", async () => {
    const { readAnalytics } = await import("../../analytics.mjs");
    const a = readAnalytics({ NEXT_PUBLIC_ANALYTICS_PROVIDER: "plausible", NEXT_PUBLIC_ANALYTICS_DOMAIN: "primus.example", NEXT_PUBLIC_ANALYTICS_SRC: "https://stats.primus.example/js/s.js" });
    const h = cspHeader(undefined, false, a.enabled ? a.origin : "");
    expect(directive(h!.value, "script-src")).toContain("https://stats.primus.example");
  });
});

describe("headers for pages and for downloaded files", () => {
  const rules = async () => (await (await import("../../next.config.mjs")).default.headers!()) as { source: string; headers: { key: string; value: string }[] }[];
  const csp = (r: { headers: { key: string; value: string }[] }) => r.headers.filter((h) => h.key.toLowerCase().startsWith("content-security-policy"));

  it("gives every page the site policy, and the download path a strict one of its own", async () => {
    const [pages, files, pictures, ...rest] = await rules();
    expect(rest.map((r) => r.source)).toEqual(["/api/admin/portal/documents/:path*", "/api/portal/documents/:path*"]); // staff and client downloads get the strict policy too
    expect(csp(rest[0])).toEqual([{ key: "Content-Security-Policy", value: "default-src 'none'; sandbox" }]);
    expect(new RegExp("^" + pages.source + "$").test("/api/portal/documents/abc/download")).toBe(false);
    expect(csp(pictures)).toEqual([{ key: "Content-Security-Policy", value: "default-src 'none'; sandbox" }]);
    expect(csp(pages)).toHaveLength(1);
    expect(csp(pages)[0].value).toContain("script-src 'self'");
    expect(csp(files)).toEqual([{ key: "Content-Security-Policy", value: "default-src 'none'; sandbox" }]);
  });
  it("keeps the page rule off the download path, so the strict policy is not replaced", async () => {
    const [pages, files, pictures] = await rules();
    const match = (source: string, path: string) => new RegExp("^" + source.replace(/:path\*/g, ".*") + "$").test(path);
    const download = "/api/admin/uploads/11111111-2222-3333-4444-555555555555/download";
    const picture = "/media/11111111-2222-3333-4444-555555555555";
    expect(match(files.source, download)).toBe(true);
    expect(match(pages.source, download)).toBe(false);
    expect(match(pictures.source, picture)).toBe(true);
    expect(match(pages.source, picture)).toBe(false);
    expect(match(files.source, picture)).toBe(false); // each path gets exactly one rule
    for (const p of ["/", "/services", "/admin/leads/1", "/admin/media", "/api/inquiries", "/api/admin/leads", "/api/admin/media", "/api/uploads", "/work/media-kit", "/insights/media"]) expect(match(pages.source, p), p).toBe(true);
  });
  it("keeps the other security headers on downloads", async () => {
    const [, files, pictures] = await rules();
    for (const rule of [files, pictures]) for (const k of ["X-Content-Type-Options", "X-Frame-Options", "Referrer-Policy", "Strict-Transport-Security"]) expect(rule.headers.some((h) => h.key === k), k).toBe(true);
  });
  it("never lets CSP_MODE switch the download policy off", async () => {
    const prev = process.env.CSP_MODE;
    process.env.CSP_MODE = "off";
    try {
      const [pages, files, pictures] = await rules();
      expect(csp(pages)).toHaveLength(0); // the page policy can be turned off by the operator...
      expect(csp(files)).toHaveLength(1); // ...the file and picture policy cannot
      expect(csp(pictures)).toHaveLength(1);
    } finally {
      if (prev === undefined) delete process.env.CSP_MODE; else process.env.CSP_MODE = prev;
    }
  });
});
