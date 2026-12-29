import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";
import { trackCsp } from "./helpers";

// Round 8d: light and dark themes, and the Services / Industries menus.
const bg = (page: Page) => page.evaluate(() => getComputedStyle(document.body).backgroundColor);
const DARK = "rgb(7, 13, 31)";
const LIGHT = "rgb(245, 247, 252)";

async function serious(page: Page) {
  const r = await new AxeBuilder({ page: page as never }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
  return r.violations.filter((v) => ["serious", "critical"].includes(v.impact ?? "")).map((v) => `${v.id} x${v.nodes.length}: ${v.nodes[0]?.target.join(" ")}`);
}

test.describe("colour themes", () => {
  test("follow the system setting when the visitor has not chosen", async ({ browser }) => {
    for (const [scheme, want] of [["dark", DARK], ["light", LIGHT]] as const) {
      const ctx = await browser.newContext({ colorScheme: scheme });
      const page = await ctx.newPage();
      await page.goto("/");
      expect(await bg(page), scheme).toBe(want);
      await ctx.close();
    }
  });

  test("the toggle switches the page, survives a reload, and is set before the page paints", async ({ browser }) => {
    const ctx = await browser.newContext({ colorScheme: "dark" });
    const page = await ctx.newPage();
    await page.goto("/");
    await page.getByRole("button", { name: "Switch to light theme" }).click();
    expect(await bg(page)).toBe(LIGHT);
    await page.reload({ waitUntil: "domcontentloaded" });
    expect(await page.evaluate(() => document.documentElement.dataset.theme)).toBe("light"); // already applied by the head script
    await page.getByRole("button", { name: "Switch to dark theme" }).click();
    expect(await bg(page)).toBe(DARK);
    await ctx.close();
  });

  test("a saved choice beats the system setting, on every public page", async ({ browser }) => {
    const ctx = await browser.newContext({ colorScheme: "dark" });
    const page = await ctx.newPage();
    await page.goto("/");
    await page.getByRole("button", { name: "Switch to light theme" }).click();
    for (const path of ["/about", "/contact", "/privacy"]) { await page.goto(path); expect(await bg(page), path).toBe(LIGHT); }
    await ctx.close();
  });

  for (const scheme of ["light", "dark"] as const) {
    test(`${scheme} theme has no serious or critical accessibility issues on the main pages`, async ({ browser }) => {
      const ctx = await browser.newContext({ colorScheme: scheme });
      const page = await ctx.newPage();
      for (const path of ["/", "/services/cybersecurity", "/start-a-project", "/book-a-consultation", "/contact", "/about", "/cookies", "/admin/login"]) {
        await page.goto(path);
        await page.waitForLoadState("networkidle");
        expect(await serious(page), `${scheme} ${path}`).toEqual([]);
      }
      await ctx.close();
    });
  }

  test("no page loads blocked by the Content Security Policy, in either theme", async ({ page }) => {
    const refused = await trackCsp(page);
    await page.goto("/");
    await page.getByRole("button", { name: /Switch to .* theme/ }).click();
    await page.reload();
    expect(await refused()).toEqual([]);
  });
});

test.describe("Services and Industries menus", () => {
  test("open on click, list every published service, and close on Escape with focus returned", async ({ page }) => {
    await page.goto("/");
    const button = page.getByRole("button", { name: "Services" });
    await expect(button).toHaveAttribute("aria-expanded", "false");
    await button.click();
    await expect(button).toHaveAttribute("aria-expanded", "true");
    await expect(page.getByRole("link", { name: "All services" })).toBeVisible();
    await expect(page.locator("#menu-services a")).not.toHaveCount(0);
    await page.keyboard.press("Escape");
    await expect(button).toHaveAttribute("aria-expanded", "false");
    await expect(button).toBeFocused();
  });

  test("work with the keyboard alone, and only one is open at a time", async ({ page }) => {
    await page.goto("/");
    await page.getByRole("button", { name: "Industries" }).focus();
    await page.keyboard.press("Enter");
    await expect(page.getByRole("button", { name: "Industries" })).toHaveAttribute("aria-expanded", "true");
    await page.keyboard.press("Tab");
    await expect(page.getByRole("link", { name: "All industries" })).toBeFocused();
    await page.getByRole("button", { name: "Services" }).click();
    await expect(page.getByRole("button", { name: "Industries" })).toHaveAttribute("aria-expanded", "false");
  });

  test("choosing a link goes to that page and leaves the menu closed", async ({ page }) => {
    await page.goto("/");
    await page.getByRole("button", { name: "Services" }).click();
    await page.locator("#menu-services").getByRole("link", { name: /Cybersecurity/ }).click();
    await expect(page).toHaveURL(/\/services\/cybersecurity/);
    await expect(page.getByRole("button", { name: "Services" })).toHaveAttribute("aria-expanded", "false");
  });

  test("an open menu in each theme has no serious or critical accessibility issues", async ({ browser }) => {
    for (const scheme of ["light", "dark"] as const) {
      const ctx = await browser.newContext({ colorScheme: scheme });
      const page = await ctx.newPage();
      await page.goto("/");
      await page.getByRole("button", { name: "Services" }).click();
      expect(await serious(page), scheme).toEqual([]);
      await ctx.close();
    }
  });
});
