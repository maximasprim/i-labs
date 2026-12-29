import { readFileSync } from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";
import { generalFaqs } from "./faqs";
import { industries } from "./industries";
import { processSteps } from "./process";
import { services } from "./services";
import { technologyGroups } from "./technologies";

// The built-in defaults are what the website shows if its API cannot be reached, and what migration 0009 loads as the starting content.
describe("built-in defaults", () => {
  it("give every service the sections the service page promises", () => {
    expect(services).toHaveLength(12);
    for (const s of services) {
      expect(s.problem.length, `${s.slug} problem`).toBeGreaterThan(20);
      expect(s.solution.length, `${s.slug} solution`).toBeGreaterThan(20);
      expect(s.items.length, `${s.slug} deliverables`).toBeGreaterThan(0);
      expect(s.faqs.length, `${s.slug} questions`).toBeGreaterThanOrEqual(3);
      expect(s.category.length).toBeGreaterThan(1);
      expect(s.summary.length).toBeGreaterThanOrEqual(10);
      expect(s.summary.length).toBeLessThanOrEqual(300);
    }
    expect(new Set(services.map((s) => s.slug)).size).toBe(12);
  });
  it("only link industries to services that exist", () => {
    const slugs = new Set(services.map((s) => s.slug));
    for (const i of industries) for (const s of i.services) expect(slugs.has(s), `${i.slug} -> ${s}`).toBe(true);
  });
  it("describe the process in seven steps and keep the technology catalogue non-empty", () => {
    expect(processSteps.map(([t]) => t)).toEqual(["Discover", "Define", "Design", "Build", "Validate", "Deploy", "Improve"]);
    expect(technologyGroups.length).toBeGreaterThanOrEqual(6);
    expect(generalFaqs.length).toBeGreaterThanOrEqual(5);
  });
  it("make no promises the brief forbids: no prices, timelines, guarantees, certifications, awards or past work", () => {
    const text = [...services.flatMap((s) => [s.problem, s.solution, s.summary, ...s.items, ...s.faqs.flatMap((f) => [f.question, f.answer])]), ...generalFaqs.flatMap((f) => [f.question, f.answer])].join("\n");
    for (const risky of [/\$\s?\d/, /\b(USD|KES|EUR)\b/, /\bguarantee/i, /\bISO ?\d/, /\bcertified\b/i, /\baward/i, /\bwe have (delivered|built|worked)/i, /\b\d+\s?(weeks|months)\b/i, /\b\d+%/]) {
      expect(text, String(risky)).not.toMatch(risky);
    }
  });
  it("match what migration 0009 loads, so a fresh database and the fallback start identical", () => {
    const sql = readFileSync(path.resolve(process.cwd(), "../../database/migrations/0009_site_content.sql"), "utf8");
    const seed = JSON.parse(sql.split("$seed$")[1]);
    expect(seed.services.map((s: { slug: string }) => s.slug)).toEqual(services.map((s) => s.slug));
    expect(seed.services).toEqual(services);
    expect(seed.industries).toEqual(industries);
    expect(seed.generalFaqs).toEqual(generalFaqs);
    expect(seed.technologies).toEqual(technologyGroups);
  });
});
