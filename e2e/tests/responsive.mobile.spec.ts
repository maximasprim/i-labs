import { expect, test } from "@playwright/test";

const PAGES = ["/", "/services", "/services/web-development", "/industries", "/about", "/contact", "/start-a-project", "/project-builder", "/book-a-consultation", "/insights", "/privacy", "/this-page-does-not-exist"];

test.describe("small screens", () => {
  for (const path of PAGES) {
    test(`${path} fits the screen without sideways scrolling`, async ({ page }) => {
      await page.goto(path);
      await page.waitForLoadState("networkidle");
      const { scroll, width } = await page.evaluate(() => ({ scroll: document.documentElement.scrollWidth, width: window.innerWidth }));
      expect(scroll, `page is ${scroll}px wide on a ${width}px screen`).toBeLessThanOrEqual(width + 1);
    });
  }

  test("the menu opens, shows the main links, works by keyboard, and a link leads somewhere", async ({ page }) => {
    await page.goto("/");
    const menu = page.getByText("Menu", { exact: true });
    await menu.click();
    const nav = page.getByRole("navigation").first();
    await expect(nav.getByRole("link", { name: "Contact" })).toBeVisible();
    await menu.click();
    await expect(nav.getByRole("link", { name: "Contact" })).toBeHidden();
    await menu.focus();
    await page.keyboard.press("Enter");
    await expect(nav.getByRole("link", { name: "Contact" })).toBeVisible();
    await nav.getByRole("link", { name: "Contact" }).click();
    await expect(page).toHaveURL(/\/contact/);
  });

  test("buttons and form fields are large enough to tap (at least 24 by 24 pixels)", async ({ page }) => {
    const tooSmall: string[] = [];
    for (const path of ["/", "/start-a-project", "/book-a-consultation"]) {
      await page.goto(path);
      const found = await page.evaluate(() =>
        [...document.querySelectorAll<HTMLElement>("button, summary, select, textarea, input:not([type=hidden]):not([type=checkbox]):not([type=radio])")]
          .filter((e) => e.offsetParent !== null && getComputedStyle(e).visibility !== "hidden" && e.getBoundingClientRect().left > -1000)
          .map((e) => ({ r: e.getBoundingClientRect(), label: (e.getAttribute("aria-label") || e.textContent || e.getAttribute("name") || e.tagName).trim().slice(0, 30) }))
          .filter((x) => x.r.width < 24 || x.r.height < 24)
          .map((x) => `${x.label} ${Math.round(x.r.width)}x${Math.round(x.r.height)}`));
      tooSmall.push(...found.map((f) => `${path}: ${f}`));
    }
    expect(tooSmall).toEqual([]);
  });

  test("the assistant window fits on a phone and its buttons can be reached", async ({ page }) => {
    await page.goto("/");
    await page.getByRole("button", { name: "Ask our assistant" }).click();
    const box = await page.getByRole("dialog").boundingBox();
    const vp = page.viewportSize()!;
    expect(box!.x).toBeGreaterThanOrEqual(0);
    expect(box!.x + box!.width).toBeLessThanOrEqual(vp.width);
    expect(box!.y).toBeGreaterThanOrEqual(0);
    const close = page.getByRole("dialog").getByRole("button", { name: "Close assistant" });
    await expect(close).toBeVisible();
    await close.click();
    await expect(page.getByRole("dialog")).toBeHidden();
  });
});
