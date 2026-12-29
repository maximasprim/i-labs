import { describe, expect, it } from "vitest";
import { entities, fromRecord, toPayload } from "./entities";

describe("toPayload", () => {
  it("converts articles: csv tags, UTC publish time, optional number", () => {
    const p = toPayload(entities.articles, { title: " Hello ", tags: "AI, Security ,, Cloud", status: "scheduled", publishAt: "2026-11-02T09:30", readingMinutes: "" });
    expect(p.title).toBe("Hello");
    expect(p.tags).toEqual(["AI", "Security", "Cloud"]);
    expect(p.publishAt).toBe("2026-11-02T09:30:00.000Z");
    expect("readingMinutes" in p).toBe(false);
    expect(toPayload(entities.articles, { readingMinutes: "7" }).readingMinutes).toBe(7);
  });
  it("omits an empty publish time", () => {
    expect("publishAt" in toPayload(entities.articles, { title: "x", publishAt: "" })).toBe(false);
  });
  it("parses image lines, keeping bad lines so the API can reject them", () => {
    const p = toPayload(entities.projects, { images: "https://a.test/1.png | Dashboard\n\nhttps://a.test/2.png\nnot a link | x" });
    expect(p.images).toEqual([
      { url: "https://a.test/1.png", alt: "Dashboard" },
      { url: "https://a.test/2.png", alt: "" },
      { url: "not a link", alt: "x" },
    ]);
  });
  it("splits product features by line", () => {
    expect(toPayload(entities.products, { features: "One\r\n\r\nTwo\n" }).features).toEqual(["One", "Two"]);
  });
  it("only emits known fields (no mass assignment)", () => {
    const p = toPayload(entities.articles, { title: "x", isAdmin: "true", id: "123" } as Record<string, string>);
    expect("isAdmin" in p).toBe(false);
    expect("id" in p).toBe(false);
  });
});

describe("fromRecord", () => {
  it("applies defaults and round-trips through toPayload", () => {
    expect(fromRecord(entities.products, {}).stage).toBe("concept");
    const rec = { name: "A", category: "AI tool", features: ["x", "y"], techStack: ["Go", "Python"], images: [{ url: "https://a.test/1.png", alt: "Shot" }], status: "published", stage: "beta", ownership: "owned" };
    const form = fromRecord(entities.products, rec);
    expect(form.features).toBe("x\ny");
    expect(form.techStack).toBe("Go, Python");
    const back = toPayload(entities.products, form);
    expect(back.features).toEqual(["x", "y"]);
    expect(back.techStack).toEqual(["Go", "Python"]);
    expect(back.images).toEqual(rec.images);
  });
  it("shows publish time in UTC for the datetime input", () => {
    expect(fromRecord(entities.articles, { publishAt: "2026-11-02T09:30:00Z" }).publishAt).toBe("2026-11-02T09:30");
  });
});
