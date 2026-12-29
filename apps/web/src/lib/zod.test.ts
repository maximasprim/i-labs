import { afterEach, describe, expect, it, vi } from "vitest";

// A strict Content Security Policy forbids `new Function`, and browsers report even a caught attempt as a violation. This proves the
// project's schemas never try, so the policy can stay strict.
afterEach(() => { vi.restoreAllMocks(); vi.resetModules(); });

describe("form validation under a strict Content Security Policy", () => {
  it("never constructs a function from text, while validating every schema the site uses", async () => {
    const real = globalThis.Function;
    let attempts = 0;
    globalThis.Function = new Proxy(real, { construct(target, args, newTarget) { attempts++; return Reflect.construct(target, args, newTarget); }, apply(target, thisArg, args) { attempts++; return Reflect.apply(target, thisArg, args); } }) as FunctionConstructor;
    try {
      vi.resetModules();
      const { inquirySchema } = await import("./inquirySchema");
      const { briefSchema } = await import("./briefSchema");
      const { consultSchema } = await import("./consultSchema");
      const { sanitizePrefill } = await import("./briefPrefill");
      expect(inquirySchema.safeParse({ fullName: "Amina Otieno", email: "a@example.com", description: "We need a customer portal for our clinics.", consent: true }).success).toBe(true);
      expect(inquirySchema.safeParse({ fullName: "" }).success).toBe(false);
      expect(briefSchema.safeParse({}).success).toBe(false);
      expect(consultSchema.safeParse({}).success).toBe(false);
      sanitizePrefill({ category: "x", features: [], platforms: [], integrations: [], objectives: "", audience: "", timeline: "", budgetRange: "", extra: "" });
    } finally {
      globalThis.Function = real;
    }
    expect(attempts).toBe(0);
  });

  it("proves the check above would notice: with the optimisation left on, zod does try", async () => {
    const real = globalThis.Function;
    let attempts = 0;
    globalThis.Function = new Proxy(real, { construct(target, args, newTarget) { attempts++; return Reflect.construct(target, args, newTarget); } }) as FunctionConstructor;
    try {
      vi.resetModules();
      const { z } = await import("zod"); // zod directly, without this project's setting
      z.config({ jitless: false });
      z.object({ a: z.string() }).safeParse({ a: "x" });
    } finally {
      globalThis.Function = real;
    }
    expect(attempts).toBeGreaterThan(0);
  });
});
