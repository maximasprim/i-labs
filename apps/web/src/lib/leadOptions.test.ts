import { describe, expect, it } from "vitest";
import { cleanLeadOptions, defaultLeadOptions } from "./leadOptions";
import { sanitizePrefill } from "./briefPrefill";
import shared from "../../../../packages/shared/lead-options.json";

describe("budget ranges and timelines", () => {
  it("the built-in defaults are exactly the shared defaults the Go API and the AI service also hold", () => {
    expect(defaultLeadOptions).toEqual({ budgetRanges: shared.budgetRanges, timelines: shared.timelines });
  });
  it("use a valid list from staff as it is, tidied", () => {
    const o = cleanLeadOptions({ budgetRanges: ["  Under   KES 500,000 ", "KES 500,000 and above"], timelines: ["This quarter"] });
    expect(o).toEqual({ budgetRanges: ["Under KES 500,000", "KES 500,000 and above"], timelines: ["This quarter"] });
  });
  it("keep commas, which are part of a choice", () => {
    expect(cleanLeadOptions({ budgetRanges: ["$5,000 to $15,000"], timelines: ["ok"] }).budgetRanges).toEqual(["$5,000 to $15,000"]);
  });
  it("fall back to the defaults for everything when there is nothing usable", () => {
    for (const junk of [undefined, null, "x", 5, [], {}, { budgetRanges: "no" }]) expect(cleanLeadOptions(junk), String(junk)).toEqual(defaultLeadOptions);
  });
  it("fall back one list at a time, so one bad list does not discard the good one", () => {
    const o = cleanLeadOptions({ budgetRanges: ["KES 1M"], timelines: ["bad; one"] });
    expect(o.budgetRanges).toEqual(["KES 1M"]);
    expect(o.timelines).toEqual(defaultLeadOptions.timelines);
  });
  it("refuse a list that could break a drop-down or an AI prompt", () => {
    for (const bad of [["a; b"], ["<b>x</b>"], ['say "free"'], ["a`b"], ["a\u0000b"], ["x".repeat(61)], [1, 2], Array(21).fill("x").map((x, i) => x + i)]) {
      expect(cleanLeadOptions({ budgetRanges: bad, timelines: ["ok"] }).budgetRanges, JSON.stringify(bad).slice(0, 30)).toEqual(defaultLeadOptions.budgetRanges);
    }
  });
  it("drop repeats, ignoring case", () => {
    expect(cleanLeadOptions({ budgetRanges: ["Same", "same", " SAME "], timelines: ["ok"] }).budgetRanges).toEqual(["Same"]);
  });
});

describe("a brief from the assistant is checked against the choices currently offered", () => {
  const brief = { category: "ai", features: [], platforms: [], integrations: [], objectives: "A patient portal for our clinics.", audience: "Clinic staff", timeline: "", budgetRange: "", extra: "" };
  const staff = { budgetRanges: ["Under KES 500,000"], timelines: ["This quarter"] };
  it("accepts a choice staff added", () => {
    const b = sanitizePrefill({ ...brief, budgetRange: "Under KES 500,000", timeline: "This quarter" }, staff)!;
    expect(b.budgetRange).toBe("Under KES 500,000");
    expect(b.timeline).toBe("This quarter");
  });
  it("drops a choice that is no longer offered, rather than passing an unknown value to the form", () => {
    const b = sanitizePrefill({ ...brief, budgetRange: defaultLeadOptions.budgetRanges[0], timeline: defaultLeadOptions.timelines[0] }, staff)!;
    expect(b.budgetRange).toBe("");
    expect(b.timeline).toBe("");
  });
  it("still works with the defaults when no options are given", () => {
    const b = sanitizePrefill({ ...brief, budgetRange: defaultLeadOptions.budgetRanges[1] })!;
    expect(b.budgetRange).toBe(defaultLeadOptions.budgetRanges[1]);
  });
});
