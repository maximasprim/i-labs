import { describe, expect, it } from "vitest";
import { services } from "./services";
import { industries } from "./industries";
import { challenges } from "./solutions";
import sitemap from "../app/sitemap";

const serviceSlugs = new Set(services.map((s) => s.slug));

describe("content integrity", () => {
  it("has 12 services and 12 industries with unique slugs", () => {
    expect(services).toHaveLength(12);
    expect(industries).toHaveLength(12);
    expect(serviceSlugs.size).toBe(12);
    expect(new Set(industries.map((i) => i.slug)).size).toBe(12);
  });
  it("only references services that exist", () => {
    for (const i of industries) for (const s of i.services) expect(serviceSlugs.has(s), `${i.slug} -> ${s}`).toBe(true);
    for (const c of challenges) for (const s of c.services) expect(serviceSlugs.has(s), `${c.id} -> ${s}`).toBe(true);
  });
  it("lists every page in the sitemap", async () => {
    const urls = (await sitemap()).map((e) => e.url);
    for (const p of ["/about", "/contact", "/privacy", "/terms", "/cookies", "/industries/ngo", "/services/ai-ml", "/work", "/insights", "/innovation-lab"]) {
      expect(urls.some((u) => u.endsWith(p)), p).toBe(true);
    }
  });
});
