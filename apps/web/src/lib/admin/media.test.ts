import { describe, expect, it } from "vitest";
import { appendLine, checkPicture, insertAtCaret, mediaLine, mediaMarkdown } from "./media";
import { entities, toPayload } from "./entities";

const m = { url: "/media/0f8e1a2b-3c4d-4e5f-8a9b-0c1d2e3f4a5b", alt: "The team at the Nairobi office" };

describe("what the library hands to the editors", () => {
  it("makes an image line the Images box understands, and it survives the trip to the API", () => {
    const line = mediaLine(m);
    expect(line).toBe("/media/0f8e1a2b-3c4d-4e5f-8a9b-0c1d2e3f4a5b | The team at the Nairobi office");
    const payload = toPayload(entities.projects, { ...Object.fromEntries(entities.projects.fields.map((f) => [f.name, ""])), images: line });
    expect(payload.images).toEqual([{ url: m.url, alt: m.alt }]);
  });
  it("keeps a description that itself contains a bar", () => {
    const payload = toPayload(entities.products, { ...Object.fromEntries(entities.products.fields.map((f) => [f.name, ""])), images: mediaLine({ url: m.url, alt: "Plan A | Plan B" }) });
    expect(payload.images).toEqual([{ url: m.url, alt: "Plan A | Plan B" }]);
  });
  it("never lets a description spill onto a second line", () => {
    expect(mediaLine({ url: m.url, alt: "one\ntwo\r\nthree" })).toBe(`${m.url} | one two three`);
    expect(mediaMarkdown({ url: m.url, alt: "one\ntwo" })).toBe(`![one two](${m.url})`);
  });
  it("makes Markdown that cannot be broken out of by the description", () => {
    expect(mediaMarkdown(m)).toBe("![The team at the Nairobi office](/media/0f8e1a2b-3c4d-4e5f-8a9b-0c1d2e3f4a5b)");
    expect(mediaMarkdown({ url: m.url, alt: "a] [b](https://evil.example) \\" })).toBe(`![a\\] \\[b\\](https://evil.example) \\\\](${m.url})`);
  });
});

describe("appendLine", () => {
  it("starts an empty box with the line", () => {
    expect(appendLine("", "x")).toBe("x");
    expect(appendLine("  \n ", "x")).toBe("x");
  });
  it("adds under what is there without blank lines", () => {
    expect(appendLine("a", "b")).toBe("a\nb");
    expect(appendLine("a\n\n\n", "b")).toBe("a\nb");
  });
});

describe("insertAtCaret", () => {
  const snip = "![x](/media/1)";
  it("fills an empty box", () => expect(insertAtCaret("", 0, snip)).toEqual({ text: snip, caret: snip.length }));
  it("puts the picture in its own paragraph in the middle of a line", () => {
    const r = insertAtCaret("Before after", 6, snip);
    expect(r.text).toBe(`Before\n\n${snip}\n\n after`);
    expect(r.text.slice(r.caret - snip.length, r.caret)).toBe(snip);
  });
  it("does not add extra blank lines when there is room already", () => {
    expect(insertAtCaret("One\n\nTwo", 5, snip).text).toBe(`One\n\n${snip}\n\nTwo`);
    expect(insertAtCaret("One\n", 4, snip).text).toBe(`One\n\n${snip}`); // a single newline would run the picture into the paragraph above
    expect(insertAtCaret("One\n\n", 5, snip).text).toBe(`One\n\n${snip}`);
    expect(insertAtCaret("Two", 0, snip).text).toBe(`${snip}\n\nTwo`);
  });
  it("copes with a caret outside the text", () => {
    expect(insertAtCaret("abc", 99, snip).text).toBe(`abc\n\n${snip}`);
    expect(insertAtCaret("abc", -5, snip).text).toBe(`${snip}\n\nabc`);
  });
});

describe("checkPicture", () => {
  const max = 4 * 1024 * 1024;
  it("accepts PNG and JPEG of any letter case", () => {
    for (const n of ["a.png", "a.PNG", "a.jpg", "a.JPEG", "a.b.jpeg"]) expect(checkPicture({ name: n, size: 10 }, max), n).toBeNull();
  });
  it("explains the rest", () => {
    expect(checkPicture({ name: "a.png", size: 0 }, max)).toMatch(/empty/);
    expect(checkPicture({ name: "a.svg", size: 10 }, max)).toMatch(/Only PNG and JPEG/);
    expect(checkPicture({ name: "a.gif", size: 10 }, max)).toMatch(/Only PNG and JPEG/);
    expect(checkPicture({ name: "a.pdf", size: 10 }, max)).toMatch(/Only PNG and JPEG/);
    expect(checkPicture({ name: "noext", size: 10 }, max)).toMatch(/Only PNG and JPEG/);
    expect(checkPicture({ name: "a.png", size: max + 1 }, max)).toBe("That picture is larger than 4 MB.");
    expect(checkPicture({ name: "a.png", size: max }, max)).toBeNull();
  });
});
