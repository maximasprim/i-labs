import { describe, expect, it } from "vitest";
import { readFileSync, readdirSync, statSync } from "node:fs";
import { join, relative } from "node:path";
import config from "../../tailwind.config";

const css = readFileSync(join(__dirname, "globals.css"), "utf8");
type Vars = Record<string, [number, number, number]>;

// Pulls the "--c-name: r g b;" declarations out of the block that starts at `open`.
function block(open: string): Vars {
  const start = css.indexOf(open);
  expect(start, open).toBeGreaterThanOrEqual(0);
  const body = css.slice(css.indexOf("{", start) + 1, css.indexOf("}", start));
  const out: Vars = {};
  for (const m of body.matchAll(/--c-([a-z]+):\s*(\d+) (\d+) (\d+);/g)) out[m[1]] = [+m[2], +m[3], +m[4]];
  return out;
}
const dark = block(":root {");
const light = block(':root[data-theme="light"]');
const systemLight = block(':root:not([data-theme="dark"])');

const lin = (c: number) => { const v = c / 255; return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4; };
const lum = ([r, g, b]: number[]) => 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b);
const ratio = (a: number[], b: number[]) => { const [x, y] = [lum(a), lum(b)].sort((p, q) => q - p); return (x + 0.05) / (y + 0.05); };
const over = (fg: number[], bg: number[], alpha: number) => fg.map((c, i) => Math.round(c * alpha + bg[i] * (1 - alpha)));

const tokens = ["ink", "navy", "edge", "signal", "volt", "mist", "white", "danger", "success", "warn"];

describe("theme colours", () => {
  it("every colour token is defined in all three places and mapped in the Tailwind config", () => {
    const colors = (config.theme?.extend as { colors: Record<string, string> }).colors;
    for (const t of tokens) {
      for (const [name, set] of [["dark", dark], ["light", light], ["system-light", systemLight]] as const) expect(set[t], `${name} ${t}`).toBeTruthy();
      expect(colors[t], t).toBe(`rgb(var(--c-${t}) / <alpha-value>)`);
    }
  });
  it("the light theme chosen by the visitor and the one chosen by the system are identical", () => {
    expect(systemLight).toEqual(light);
  });
  it("tells the browser which scheme each theme is, so form controls and scrollbars match", () => {
    expect(css).toMatch(/:root \{[^}]*color-scheme: dark/);
    expect(css).toMatch(/:root\[data-theme="light"\] \{[^}]*color-scheme: light/);
  });

  for (const [name, t] of [["dark", dark], ["light", light]] as const) {
    describe(`${name} theme contrast (WCAG AA: 4.5 for text)`, () => {
      for (const surface of ["ink", "navy"] as const) {
        // The faintest text opacity used anywhere is checked separately below, so this covers every step from 60% up.
        for (const alpha of [1, 0.9, 0.8, 0.75, 0.7, 0.6]) {
          it(`text-mist/${Math.round(alpha * 100)} on ${surface}`, () => expect(ratio(over(t.mist, t[surface], alpha), t[surface])).toBeGreaterThanOrEqual(4.5));
        }
        it(`accent text on ${surface}`, () => expect(ratio(t.signal, t[surface])).toBeGreaterThanOrEqual(4.5));
        it(`status text (danger, success, warn) on ${surface}`, () => { for (const k of ["danger", "success", "warn"]) expect(ratio(t[k], t[surface]), k).toBeGreaterThanOrEqual(4.5); });
      }
      it("the primary button (ink text on the accent) and its hover (ink text on white)", () => {
        expect(ratio(t.ink, t.signal)).toBeGreaterThanOrEqual(4.5);
        expect(ratio(t.ink, t.white)).toBeGreaterThanOrEqual(4.5);
      });
      it("emphasis text (white) on both surfaces", () => { for (const s of ["ink", "navy"]) expect(ratio(t.white, t[s]), s).toBeGreaterThanOrEqual(4.5); });
    });
  }
  it("the violet used for the one small label is readable on the page background in both themes", () => {
    expect(ratio(dark.volt, dark.ink)).toBeGreaterThanOrEqual(4.5);
    expect(ratio(light.volt, light.ink)).toBeGreaterThanOrEqual(4.5);
  });
});

function sources(dir: string): string[] {
  return readdirSync(dir).flatMap((f) => {
    const p = join(dir, f);
    return statSync(p).isDirectory() ? sources(p) : /\.(tsx?)$/.test(f) && !/\.test\./.test(f) ? [p] : [];
  });
}
const files = sources(join(__dirname, ".."));

describe("the source keeps to the theme", () => {
  it("never uses text fainter than 60% (it would fail contrast in the light theme)", () => {
    const bad = files.flatMap((f) => [...readFileSync(f, "utf8").matchAll(/text-mist\/(\d+)/g)].filter((m) => +m[1] < 60).map((m) => `${relative(__dirname, f)}: ${m[0]}`));
    expect(bad).toEqual([]);
  });
  it("uses the status tokens, not fixed red, green or amber shades that only suit a dark page", () => {
    const bad = files.flatMap((f) => [...readFileSync(f, "utf8").matchAll(/\b(?:text|border|bg)-(?:red|green|emerald|amber|yellow|orange|rose|lime)-\d+/g)].map((m) => `${relative(__dirname, f)}: ${m[0]}`));
    expect(bad).toEqual([]);
  });
  it("draws no component in a fixed colour, except the brand mark which looks the same in both themes", () => {
    const bad = files.filter((f) => !f.endsWith("Nav.tsx")).flatMap((f) => [...readFileSync(f, "utf8").matchAll(/["'`]#[0-9a-fA-F]{3,8}["'`]/g)].map((m) => `${relative(__dirname, f)}: ${m[0]}`));
    expect(bad).toEqual([]);
  });
});
