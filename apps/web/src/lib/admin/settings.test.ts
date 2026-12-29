import { describe, expect, it } from "vitest";
import { fieldErrors, parseRecipients, recipientsText, sourceNote } from "./settings";

describe("recipient list", () => {
  it("accepts one per line, or separated by commas, semicolons or spaces, and drops blanks", () => {
    expect(parseRecipients("a@x.com\nb@x.com, c@x.com;d@x.com  e@x.com\n\n")).toEqual(["a@x.com", "b@x.com", "c@x.com", "d@x.com", "e@x.com"]);
    expect(parseRecipients("")).toEqual([]);
    expect(parseRecipients("   \n ")).toEqual([]);
  });
  it("round-trips through the text box", () => {
    expect(parseRecipients(recipientsText(["a@x.com", "b@x.com"]))).toEqual(["a@x.com", "b@x.com"]);
  });
});

describe("where notifications go", () => {
  it("says so plainly in each case", () => {
    expect(sourceNote({ source: "saved", fallback: [] })).toMatch(/list above/);
    expect(sourceNote({ source: "deployment", fallback: ["env@example.com"] })).toContain("env@example.com");
    expect(sourceNote({ source: "none", fallback: [] })).toMatch(/No one is set to receive/);
  });
});

describe("server messages", () => {
  it("are read per field, ignoring anything that is not text", () => {
    expect(fieldErrors({ error: { fields: { email: "Bad", "social.x": "Worse", odd: 5 } } })).toEqual({ email: "Bad", "social.x": "Worse" });
    for (const junk of [null, undefined, "x", {}, { error: {} }, { error: { fields: "nope" } }]) expect(fieldErrors(junk)).toEqual({});
  });
});

import { choicesText, parseChoices, savedNote } from "./settings";

describe("budget and timeline lists", () => {
  it("are one choice per line, and commas stay inside a choice", () => {
    expect(parseChoices("Under $5,000\n$5,000 to $15,000, or more\n\n  KES   1M  \r\nFlexible")).toEqual(["Under $5,000", "$5,000 to $15,000, or more", "KES 1M", "Flexible"]);
    expect(parseChoices("")).toEqual([]);
    expect(parseChoices(" \n \n")).toEqual([]);
  });
  it("round-trip through the text box", () => {
    const list = ["Under $5,000", "$5,000 to $15,000"];
    expect(parseChoices(choicesText(list))).toEqual(list);
  });
  it("explain a save in plain words", () => {
    expect(savedNote({})).toBe("Saved.");
    expect(savedNote({ rescored: 1 })).toBe("Saved. 1 lead was rescored.");
    expect(savedNote({ rescored: 12, unscored: ["KES 1M", "Next year"] })).toBe("Saved. 12 leads were rescored. New choices start with 0 scoring points until you set them under Lead scoring: KES 1M, Next year.");
    expect(savedNote({ rescored: 0, unscored: [] })).toBe("Saved. 0 leads were rescored.");
  });
});
