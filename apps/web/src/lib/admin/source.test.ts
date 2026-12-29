import { describe, expect, it } from "vitest";
import { isConsultation, sourceLabel } from "./format";

describe("lead source labels", () => {
  it.each([["website", "Website form"], ["project_builder", "Project builder"], ["project_builder_consultation", "Project builder"], ["assistant_brief", "Assistant brief"], ["consultation", "Consultation booking"], ["assistant_brief_consultation", "Assistant brief"], ["something_new", "something new"]])("%s -> %s", (s, label) => {
    expect(sourceLabel(s)).toBe(label);
  });
  it("detects consultation requests from the suffix", () => {
    expect(isConsultation("assistant_brief_consultation")).toBe(true);
    expect(isConsultation("project_builder_consultation")).toBe(true);
    expect(isConsultation("consultation")).toBe(true);
    expect(isConsultation("assistant_brief")).toBe(false);
  });
});
