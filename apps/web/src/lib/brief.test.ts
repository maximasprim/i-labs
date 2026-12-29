import { describe, expect, it } from "vitest";
import { buildRequirements, scopeSize } from "./brief";
import { briefSchema } from "./briefSchema";

const base = { category: "saas", features: ["Public API"], platforms: ["Web"], objectives: "Launch a billing platform for clinics.", audience: "Clinic managers", integrations: [] };

describe("buildRequirements", () => {
  it("labels output as preliminary and not a quote", () => {
    const md = buildRequirements(base);
    expect(md).toContain("preliminary");
    expect(md).toContain("not a quote");
    expect(md).toContain("SaaS product");
  });
  it("handles empty selections and consultation flag", () => {
    const md = buildRequirements({ ...base, features: [], requestConsultation: true });
    expect(md).toContain("None selected");
    expect(md).toContain("asked for a consultation");
  });
  it("never includes a price or duration estimate of its own", () => {
    expect(buildRequirements(base)).not.toMatch(/\$\d|weeks|months/);
  });
});

describe("scopeSize", () => {
  it("grows with selections", () => {
    expect(scopeSize(["a"], ["Web"], [])).toBe("Small");
    expect(scopeSize(["a", "b", "c", "d"], ["Web", "iOS"], ["x"])).toBe("Medium");
    expect(scopeSize(Array(8).fill("f"), ["Web", "iOS"], ["x", "y", "z"])).toBe("Large");
  });
});

describe("briefSchema", () => {
  const contact = { fullName: "Amina Otieno", email: "amina@example.com", consent: true as const };
  it("accepts a valid brief", () => {
    expect(briefSchema.safeParse({ ...base, ...contact }).success).toBe(true);
  });
  it("accepts the assistant label and keeps it, but drops unknown fields", () => {
    const r = briefSchema.safeParse({ ...base, ...contact, fromAssistant: true, isAdmin: true });
    expect(r.success && r.data.fromAssistant).toBe(true);
    expect(r.success && "isAdmin" in r.data).toBe(false);
  });
  it("rejects unknown categories and missing consent", () => {
    expect(briefSchema.safeParse({ ...base, ...contact, category: "nope" }).success).toBe(false);
    expect(briefSchema.safeParse({ ...base, ...contact, consent: false }).success).toBe(false);
  });
});
