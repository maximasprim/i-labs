import { expect, test } from "@playwright/test";
import { trackCsp, watch } from "./helpers";

test.describe("public website", () => {
  test("home page renders and its main call to action works", async ({ page }) => {
    const problems = watch(page);
    await page.goto("/");
    await expect(page).toHaveTitle(/PriMus/);
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    await page.getByRole("link", { name: /start a project/i }).first().click();
    await expect(page).toHaveURL(/\/start-a-project/);
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    expect(problems).toEqual([]);
  });

  test("every internal link found on the main pages leads somewhere that works", async ({ page, request }) => {
    const seen = new Set<string>();
    for (const start of ["/", "/services", "/industries", "/insights", "/about", "/contact"]) {
      await page.goto(start);
      for (const href of await page.locator("a[href]").evaluateAll((els) => els.map((e) => (e as HTMLAnchorElement).getAttribute("href") ?? ""))) {
        if (href.startsWith("/") && !href.startsWith("//") && !href.startsWith("/admin")) seen.add(href.split("#")[0] || "/");
      }
    }
    expect(seen.size).toBeGreaterThan(20);
    const broken: string[] = [];
    for (const href of seen) {
      const res = await request.get(href);
      if (res.status() >= 400) broken.push(`${res.status()} ${href}`);
    }
    expect(broken).toEqual([]);
  });

  test("the solutions explorer is interactive and changes what it recommends", async ({ page }) => {
    await page.goto("/");
    const group = page.getByRole("radiogroup").first();
    const options = group.getByRole("radio");
    expect(await options.count()).toBeGreaterThanOrEqual(7);
    await options.nth(0).click();
    const results = page.locator("#explorer-results, [aria-live]").filter({ has: page.locator('a[href^="/services/"]') }).first();
    await expect(results).toBeVisible();
    const first = await results.locator('a[href^="/services/"]').evaluateAll((a) => a.map((x) => x.getAttribute("href")));
    await options.nth(3).click();
    await expect.poll(async () => (await results.locator('a[href^="/services/"]').evaluateAll((a) => a.map((x) => x.getAttribute("href")))).join()).not.toBe(first.join());
    await expect(results.locator('a[href^="/start-a-project"]').first()).toBeVisible();
  });

  test("all twelve services and industries have working pages", async ({ page }) => {
    for (const [index, prefix] of [["/services", "/services/"], ["/industries", "/industries/"]] as const) {
      await page.goto(index);
      const hrefs = [...new Set(await page.locator(`main a[href^="${prefix}"]`).evaluateAll((a) => a.map((x) => x.getAttribute("href") ?? "")))];
      expect(hrefs.length, `${index} should list 12 entries`).toBe(12);
      for (const href of hrefs) {
        const res = await page.goto(href);
        expect(res?.status(), href).toBe(200);
        await expect(page.getByRole("heading", { level: 1 }), href).toBeVisible();
      }
    }
  });

  test("insights shows published articles only, and a published article opens", async ({ page, request }) => {
    await page.goto("/insights");
    await expect(page.getByText("Building secure client portals").first()).toBeVisible();
    await expect(page.getByText("A draft that must stay hidden")).toHaveCount(0);
    await page.getByRole("link", { name: /Building secure client portals/ }).first().click();
    await expect(page.getByRole("heading", { level: 1, name: /secure client portals/i })).toBeVisible();
    expect((await request.get("/insights/e2e-hidden-draft")).status()).toBe(404);
  });

  test("an unknown address shows a helpful 404 page, not a blank screen", async ({ page }) => {
    const res = await page.goto("/this-page-does-not-exist");
    expect(res?.status()).toBe(404);
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    await expect(page.getByRole("link", { name: /home|back/i }).first()).toBeVisible();
  });

  test("search engines get a sitemap and robots file that match the site", async ({ request }) => {
    const robots = await (await request.get("/robots.txt")).text();
    expect(robots).toMatch(/Sitemap:\s*\S+\/sitemap\.xml/i);
    expect(robots).toMatch(/Disallow:\s*\/admin/i);
    const sitemap = await (await request.get("/sitemap.xml")).text();
    for (const path of ["/services/web-development", "/industries", "/about", "/start-a-project", "/insights/e2e-secure-client-portals"]) expect(sitemap, path).toContain(path);
    expect(sitemap).not.toContain("e2e-hidden-draft");
    expect(sitemap).not.toContain("/admin");
  });

  test("key pages have their own title, description, canonical address and valid structured data", async ({ page }) => {
    const titles = new Map<string, string>();
    const problems: string[] = [];
    for (const path of ["/", "/services", "/services/web-development", "/industries", "/about", "/contact", "/privacy", "/start-a-project"]) {
      await page.goto(path);
      const title = await page.title();
      if (title.length < 10) problems.push(`${path}: title too short`);
      if (titles.has(title)) problems.push(`${path}: same title as ${titles.get(title)} ("${title}")`);
      titles.set(title, path);
      if (((await page.locator('meta[name="description"]').getAttribute("content", { timeout: 2000 }).catch(() => "")) ?? "").length < 50) problems.push(`${path}: description missing or too short`);
      if (!(await page.locator('link[rel="canonical"]').count())) problems.push(`${path}: no canonical address`);
      for (const json of await page.locator('script[type="application/ld+json"]').allTextContents()) {
        try { JSON.parse(json); } catch { problems.push(`${path}: structured data is not valid JSON`); }
      }
    }
    expect(problems).toEqual([]);
  });

  test("responses carry the basic security headers and do not advertise the framework", async ({ request }) => {
    const h = (await request.get("/")).headers();
    expect(h["x-content-type-options"]).toBe("nosniff");
    expect(h["x-frame-options"]).toMatch(/deny|sameorigin/i);
    expect(h["referrer-policy"]).toBeTruthy();
    expect(h["x-powered-by"]).toBeUndefined();
  });

  test("a Content Security Policy is sent on public pages, the admin login and error pages", async ({ request }) => {
    for (const path of ["/", "/services", "/insights", "/admin/login", "/this-page-does-not-exist"]) {
      const csp = (await request.get(path)).headers()["content-security-policy"] ?? "";
      expect(csp, path).toContain("default-src 'self'");
      expect(csp, path).toContain("frame-ancestors 'none'");
      expect(csp, path).toContain("object-src 'none'");
      expect(csp, path).not.toContain("unsafe-eval");
    }
  });

  test("the browser really enforces it: a script from another website is blocked", async ({ page }) => {
    await page.goto("/");
    const outcome = await page.evaluate(
      () => new Promise<string>((resolve) => {
        document.addEventListener("securitypolicyviolation", (e) => resolve(`blocked by ${e.effectiveDirective}`), { once: true });
        const s = document.createElement("script");
        s.src = "http://evil.example/steal.js";
        s.onload = () => resolve("LOADED");
        document.head.appendChild(s);
        setTimeout(() => resolve("no violation seen"), 4000);
      }),
    );
    expect(outcome).toMatch(/^blocked by script-src/);
  });

  test("none of the site's own pages, nor the open chat window, break the policy", async ({ page }) => {
    const violations = await trackCsp(page);
    for (const path of ["/", "/services", "/services/web-development", "/industries", "/about", "/contact", "/start-a-project", "/project-builder", "/book-a-consultation", "/work", "/innovation-lab", "/insights", "/insights/e2e-secure-client-portals", "/privacy", "/this-page-does-not-exist"]) {
      await page.goto(path);
      await page.waitForLoadState("networkidle");
      expect(await violations(), path).toEqual([]);
    }
    await page.goto("/");
    await page.getByRole("button", { name: "Ask our assistant" }).click();
    await page.getByPlaceholder("Describe what you need").fill("We need a secure client portal");
    await page.getByRole("button", { name: "Send" }).click();
    await expect(page.getByRole("dialog").locator('a[href^="/services/"], a[href^="/insights/"]').first()).toBeVisible({ timeout: 15_000 });
    expect(await violations(), "chat window").toEqual([]);
  });
});

test("every page declares the site icon and it loads, so browsers never ask for a missing favicon", async ({ page, request }) => {
  const missing: string[] = [];
  page.on("response", (r) => { if (r.url().endsWith("/favicon.ico")) missing.push(`${r.status()} ${r.url()}`); });
  for (const path of ["/", "/services", "/contact", "/insights"]) {
    await page.goto(path);
    const href = await page.locator('link[rel~="icon"]').first().getAttribute("href");
    expect(href, path).toMatch(/icon\.svg/);
    const res = await request.get(href!);
    expect(res.status(), path).toBe(200);
    expect(res.headers()["content-type"]).toContain("image/svg+xml");
  }
  expect(missing).toEqual([]);
});
