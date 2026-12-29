import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

const svg = readFileSync(new URL("../app/icon.svg", import.meta.url), "utf8");
const nav = readFileSync(new URL("../components/Nav.tsx", import.meta.url), "utf8");

describe("the site icon", () => {
  it("is a plain picture: no script, no event handlers, no outside references", () => {
    expect(svg).toMatch(/^<svg [^>]*xmlns="http:\/\/www\.w3\.org\/2000\/svg"/);
    for (const bad of ["<script", "onload", "onclick", "href=", "<image", "<foreignObject", "<style", "url("]) expect(svg.toLowerCase(), bad).not.toContain(bad.toLowerCase());
  });
  it("is the same mark as the one in the page header, so the two never drift apart", () => {
    // Compare the shapes, whatever the attribute spelling (SVG uses stroke-width, JSX uses strokeWidth).
    const norm = (s: string) => s.replace(/strokeWidth/g, "stroke-width").replace(/strokeLinecap/g, "stroke-linecap").replace(/\s+/g, " ");
    for (const shape of ['<path d="M8 19V7h5a3.5 3.5 0 010 7H8"', '<circle cx="18.5" cy="18.5" r="2" fill="#7B61FF"', '<rect x="1" y="1" width="24" height="24" rx="7" fill="#0C1736" stroke="#2DD4F0"']) {
      expect(norm(svg), shape).toContain(shape);
      expect(norm(nav), shape).toContain(shape);
    }
  });
});
