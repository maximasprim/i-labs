import { describe, expect, it } from "vitest";
import fs from "node:fs";
import path from "node:path";
import { site } from "@/config/site";

// The budget and timeline choices must match packages/shared/lead-options.json, which the lead-scoring defaults
// (Go) and the AI service are tested against. If this fails, update the file and the matching code together.
describe("shared lead options", () => {
  const file = path.resolve(__dirname, "../../../../packages/shared/lead-options.json");
  it.skipIf(!fs.existsSync(file))("match the website's budget and timeline choices exactly", () => {
    const shared = JSON.parse(fs.readFileSync(file, "utf8"));
    expect([...site.budgetRanges]).toEqual(shared.budgetRanges);
    expect([...site.timelines]).toEqual(shared.timelines);
  });
});
