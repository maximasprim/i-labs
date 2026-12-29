import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ThemeToggle } from "./ThemeToggle";
import { THEME_KEY, themeInitScript } from "@/lib/theme";

const system = (light: boolean) => vi.stubGlobal("matchMedia", (q: string) => ({ matches: light && q.includes("light"), media: q, addEventListener: () => {}, removeEventListener: () => {} }));
beforeEach(() => { localStorage.clear(); delete document.documentElement.dataset.theme; system(false); });
afterEach(() => { cleanup(); vi.unstubAllGlobals(); delete document.documentElement.dataset.theme; });

describe("theme toggle", () => {
  it("follows a dark system setting and offers the light theme", async () => {
    render(<ThemeToggle />);
    expect((await screen.findByRole("button", { name: "Switch to light theme" })).hasAttribute("disabled")).toBe(false);
  });
  it("follows a light system setting and offers the dark theme", async () => {
    system(true);
    render(<ThemeToggle />);
    expect(await screen.findByRole("button", { name: "Switch to dark theme" })).toBeTruthy();
  });
  it("switches the whole page, remembers the choice, and the label follows", async () => {
    const user = userEvent.setup();
    render(<ThemeToggle />);
    await user.click(await screen.findByRole("button", { name: "Switch to light theme" }));
    expect(document.documentElement.dataset.theme).toBe("light");
    expect(localStorage.getItem(THEME_KEY)).toBe("light");
    await user.click(screen.getByRole("button", { name: "Switch to dark theme" }));
    expect(document.documentElement.dataset.theme).toBe("dark");
    expect(localStorage.getItem(THEME_KEY)).toBe("dark");
  });
  it("starts from a saved choice, even against the system setting", async () => {
    system(true); document.documentElement.dataset.theme = "dark";
    render(<ThemeToggle />);
    expect(await screen.findByRole("button", { name: "Switch to light theme" })).toBeTruthy();
  });
  it("still switches when browser storage is blocked, it just does not persist", async () => {
    const user = userEvent.setup();
    const set = vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => { throw new Error("blocked"); });
    render(<ThemeToggle />);
    await user.click(await screen.findByRole("button", { name: "Switch to light theme" }));
    expect(document.documentElement.dataset.theme).toBe("light");
    set.mockRestore();
  });
});

describe("the script that applies a saved theme before the page paints", () => {
  const run = () => new Function(themeInitScript)();
  it("applies a saved light or dark choice", () => {
    localStorage.setItem(THEME_KEY, "light"); run(); expect(document.documentElement.dataset.theme).toBe("light");
    localStorage.setItem(THEME_KEY, "dark"); run(); expect(document.documentElement.dataset.theme).toBe("dark");
  });
  it("ignores anything else a stored value might hold", () => {
    for (const v of ["<script>", "blue", "", "LIGHT"]) { delete document.documentElement.dataset.theme; localStorage.setItem(THEME_KEY, v); run(); expect(document.documentElement.dataset.theme, v).toBeUndefined(); }
  });
  it("does nothing, and does not throw, when storage is blocked", () => {
    const get = vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => { throw new Error("blocked"); });
    expect(run).not.toThrow(); expect(document.documentElement.dataset.theme).toBeUndefined();
    get.mockRestore();
  });
});
