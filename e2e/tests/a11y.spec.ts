import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";

const PAGES = [
  "/", "/services", "/services/web-development", "/services/cybersecurity", "/industries", "/industries/ngo", "/about", "/contact", "/start-a-project",
  "/project-builder", "/book-a-consultation", "/work", "/innovation-lab", "/insights", "/insights/e2e-secure-client-portals",
  "/privacy", "/terms", "/cookies", "/this-page-does-not-exist", "/admin/login",
];

async function scan(page: Page) {
  const r = await new AxeBuilder({ page: page as never }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
  return r.violations.map((v) => ({ id: v.id, impact: v.impact ?? "minor", help: v.help, count: v.nodes.length, example: v.nodes[0]?.target.join(" ") ?? "" }));
}

// Serious and critical findings fail the run. Lesser ones are listed in the test output so they stay visible.
test.describe("accessibility (WCAG 2.2 AA, automated checks)", () => {
  for (const path of PAGES) {
    test(`${path} has no serious or critical issues`, async ({ page }, info) => {
      await page.goto(path);
      await page.waitForLoadState("networkidle");
      const found = await scan(page);
      const minor = found.filter((f) => !["serious", "critical"].includes(f.impact));
      if (minor.length) info.annotations.push({ type: "minor", description: minor.map((m) => `${m.id} (${m.impact}, ${m.count}x) ${m.example}`).join("; ") });
      expect(found.filter((f) => ["serious", "critical"].includes(f.impact)), `${path}`).toEqual([]);
    });
  }

  test("the open assistant window has no serious or critical issues", async ({ page }) => {
    await page.goto("/");
    await page.getByRole("button", { name: "Ask our assistant" }).click();
    await expect(page.getByRole("dialog")).toBeVisible();
    const found = await scan(page);
    expect(found.filter((f) => ["serious", "critical"].includes(f.impact))).toEqual([]);
  });

  test("the form with its error messages showing has no serious or critical issues", async ({ page }) => {
    await page.goto("/start-a-project");
    await page.getByRole("button", { name: "Send inquiry" }).click();
    await expect(page.getByRole("alert").first()).toBeVisible();
    const found = await scan(page);
    expect(found.filter((f) => ["serious", "critical"].includes(f.impact))).toEqual([]);
  });

  test("people who ask for reduced motion get a page that does not animate", async ({ browser }) => {
    const context = await browser.newContext({ reducedMotion: "reduce" });
    const page = await context.newPage();
    await page.goto("/");
    const running = await page.evaluate(() => document.getAnimations().filter((a) => a.playState === "running" && (a.effect?.getComputedTiming().iterations ?? 1) === Infinity).length);
    expect(running, "endless animations still running with reduced motion on").toBe(0);
    await context.close();
  });
});
