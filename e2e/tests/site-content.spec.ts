import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";
import { adminGet, signInAs, trackCsp } from "./helpers";

const uniq = () => Math.random().toString(36).slice(2, 8);

/** Makes a change through the website's own admin route, exactly as the admin screens do, so the public site refreshes at once. */
async function viaSite(page: Page, method: "POST" | "PUT", path: string, data: unknown) {
  return page.request.fetch(`/api/admin${path}`, { method, headers: { "X-Requested-With": "pm-admin", "Content-Type": "application/json" }, data });
}

async function fillService(page: Page, f: { title: string; category?: string; summary?: string; problem?: string; solution?: string; deliverables?: string; status?: string; featured?: boolean }) {
  await page.getByLabel(/^Service name/).fill(f.title);
  await page.getByLabel(/^Category/).fill(f.category ?? "E2E Category");
  await page.getByLabel(/^Summary/).fill(f.summary ?? "A service created by the browser test.");
  if (f.problem !== undefined) await page.getByLabel("The problem").fill(f.problem);
  if (f.solution !== undefined) await page.getByLabel("How we help").fill(f.solution);
  if (f.deliverables !== undefined) await page.getByLabel("What we deliver").fill(f.deliverables);
  if (f.featured !== undefined) await page.getByLabel("Show on the home page").setChecked(f.featured);
  if (f.status) await page.getByLabel("Status").selectOption(f.status);
}

test.describe("what visitors see of the services", () => {
  test("the overview groups the twelve services under four categories, each with a working page", async ({ page }) => {
    await page.goto("/services");
    await expect(page.locator("main").getByRole("heading", { level: 2 })).toHaveText(["Build", "Data & AI", "Secure & operate", "Advise & train"]);
    const hrefs = await page.locator('main a[href^="/services/"]').evaluateAll((a) => a.map((x) => x.getAttribute("href") ?? ""));
    expect(new Set(hrefs).size).toBe(12);
  });

  test("every service page explains the problem, the solution, what is delivered, the process, the technology and the questions", async ({ page, request }) => {
    const hrefs = [...new Set(await (async () => { await page.goto("/services"); return page.locator('main a[href^="/services/"]').evaluateAll((a) => a.map((x) => x.getAttribute("href") ?? "")); })())];
    const violations = await trackCsp(page);
    for (const href of hrefs) {
      await page.goto(href);
      for (const h of ["The problem", "How we help", "What we deliver", "How we work together", "Relevant technology", "Questions"]) {
        await expect(page.getByRole("heading", { level: 2, name: h }), `${href}: ${h}`).toBeVisible();
      }
      expect(await page.locator("main details").count(), href).toBeGreaterThanOrEqual(3);
      await expect(page.locator("main").getByRole("link", { name: "Start a project" })).toHaveAttribute("href", /\/start-a-project\?service=/);
      for (const json of await page.locator('script[type="application/ld+json"]').allTextContents()) expect(() => JSON.parse(json)).not.toThrow();
    }
    expect(await violations()).toEqual([]);
    expect((await request.get("/services/no-such-service")).status()).toBe(404);
  });

  test("a question opens and closes with the keyboard and its answer becomes visible", async ({ page }) => {
    await page.goto("/services/cybersecurity");
    const first = page.locator("main details").first();
    const answer = first.locator("p");
    await expect(answer).toBeHidden();
    await first.locator("summary").focus();
    await page.keyboard.press("Enter");
    await expect(answer).toBeVisible();
    await page.keyboard.press("Enter");
    await expect(answer).toBeHidden();
  });

  test("the home page shows the services and the technology groups, and the contact page the common questions", async ({ page }) => {
    await page.goto("/");
    expect(await page.locator('#services a[href^="/services/"]').count()).toBe(12);
    await expect(page.getByRole("heading", { level: 3, name: "Frontend" })).toBeVisible();
    await expect(page.getByText("Next.js, React, TypeScript, Tailwind CSS")).toBeVisible();
    await page.goto("/contact");
    await expect(page.getByRole("heading", { level: 2, name: "Common questions" })).toBeVisible();
    expect(await page.locator("main details").count()).toBe(6);
    const options = await page.getByLabel("Service needed").locator("option").count();
    expect(options).toBeGreaterThanOrEqual(13); // twelve services plus the empty choice
  });
});

test.describe("staff manage the content", () => {
  test("an editor changes a service and the public pages follow at once", async ({ page, context, request }) => {
    await signInAs(context, request, "editor");
    const list = await (await adminGet(request, "editor", "/services?q=web-development")).json();
    const row = list.data.find((r: { slug: string }) => r.slug === "web-development");
    const record = (await (await adminGet(request, "editor", `/services/${row.id}`)).json()).data;
    const marker = `Edited by the browser test ${uniq()}, then put back.`;
    try {
      await page.goto(`/admin/services/${row.id}`);
      await expect(page.getByLabel(/^Service name/)).toHaveValue(record.title);
      await page.getByLabel(/^Summary/).fill(marker);
      await page.getByRole("button", { name: /^Save/ }).click();
      await expect(page.getByRole("status").filter({ hasText: /^Saved/ })).toBeVisible();
      await page.goto("/services/web-development");
      await expect(page.getByText(marker)).toBeVisible();
      await page.goto("/services");
      await expect(page.getByText(marker)).toBeVisible();
      await page.goto("/");
      await expect(page.getByText(marker)).toBeVisible();
    } finally {
      const { id: _id, updatedAt: _u, ...original } = record;
      await viaSite(page, "PUT", `/services/${row.id}`, original);
    }
    await page.goto("/services/web-development");
    await expect(page.getByText(marker)).toHaveCount(0);
  });

  test("a new service is hidden as a draft, refused until it is complete, then published, listed, in the sitemap, and archived again", async ({ page, context, request }) => {
    await signInAs(context, request, "owner");
    const tag = uniq();
    const title = `E2E Service ${tag}`;
    const slug = `e2e-service-${tag}`;

    // 1. a draft needs only a name, a category and a summary, and is invisible
    await page.goto("/admin/services/new");
    await fillService(page, { title, status: "draft" });
    await page.getByRole("button", { name: "Create service" }).click();
    await expect(page).toHaveURL(new RegExp(`/admin/services/[0-9a-f-]{36}\\?saved=1`));
    await expect(page.getByText("Created.")).toBeVisible();
    const editUrl = page.url().split("?")[0];
    expect((await request.get(`/services/${slug}`)).status()).toBe(404);

    // 2. publishing without the problem, the solution and a deliverable is refused, with the reason next to each field
    await page.getByLabel("Status").selectOption("published");
    await page.getByRole("button", { name: /^Save/ }).click();
    await expect(page.getByText("Describe the problem before publishing.")).toBeVisible();
    await expect(page.getByText("Describe the solution before publishing.")).toBeVisible();
    await expect(page.getByText("List at least one deliverable before publishing.")).toBeVisible();
    await expect(page.getByLabel("The problem")).toHaveAttribute("aria-invalid", "true");
    expect((await request.get(`/services/${slug}`)).status()).toBe(404);

    // 3. fill them in and publish
    await page.getByLabel("The problem").fill("A real problem that this service is here to solve.");
    await page.getByLabel("How we help").fill("A real way that we go about solving it.");
    await page.getByLabel("What we deliver").fill("First deliverable\nSecond deliverable");
    await page.getByLabel("Technologies").fill("Go, PostgreSQL");
    await page.getByRole("button", { name: /^Save/ }).click();
    await expect(page.getByRole("status").filter({ hasText: /^Saved/ })).toBeVisible();

    await page.goto(`/services/${slug}`);
    await expect(page.getByRole("heading", { level: 1, name: title })).toBeVisible();
    await expect(page.getByText("A real problem that this service is here to solve.")).toBeVisible();
    await expect(page.getByText("Second deliverable")).toBeVisible();
    await expect(page.getByText("Go, PostgreSQL")).toBeVisible();
    await page.goto("/services");
    const group = page.getByRole("heading", { level: 2, name: "E2E Category" }).locator("xpath=ancestor::section[1]");
    await expect(group.getByRole("link", { name: new RegExp(title) })).toBeVisible();
    expect(await (await request.get("/sitemap.xml")).text()).toContain(`/services/${slug}`);
    await page.goto("/start-a-project");
    await expect(page.getByLabel("Service needed").locator(`option[value="${slug}"]`)).toHaveCount(1);

    // 4. archive it: everything goes away at once
    await page.goto(editUrl);
    await page.getByLabel("Status").selectOption("archived");
    await page.getByRole("button", { name: /^Save/ }).click();
    await expect(page.getByRole("status").filter({ hasText: /^Saved/ })).toBeVisible();
    expect((await request.get(`/services/${slug}`)).status()).toBe(404);
    await page.goto("/services");
    await expect(page.getByRole("link", { name: new RegExp(title) })).toHaveCount(0);
    expect(await (await request.get("/sitemap.xml")).text()).not.toContain(slug);
  });

  test("a question shows on its service, and goes away with it", async ({ page, context, request }) => {
    await signInAs(context, request, "editor");
    const tag = uniq(); const slug = `e2e-faq-svc-${tag}`;
    const created = await viaSite(page, "POST", "/services", { slug, title: `E2E FAQ Service ${tag}`, summary: "A service for the question test.", category: "E2E Category", problem: "A problem to solve here.", solution: "A solution that we offer.", deliverables: ["One"], technologies: [], featured: false, sortOrder: 950, status: "published" });
    expect(created.status()).toBe(201);
    const svcId = (await created.json()).data.id;

    await page.goto("/admin/faqs/new");
    await page.getByLabel(/^Question/).fill(`Does the browser test work ${tag}?`);
    await page.getByLabel(/^Answer/).fill("Yes, it does, and this answer proves it.");
    await page.getByLabel(/^Service/).fill(slug);
    await page.getByLabel("Status").selectOption("published");
    await page.getByRole("button", { name: "Create question" }).click();
    await expect(page.getByText("Created.")).toBeVisible();

    await page.goto(`/services/${slug}`);
    await expect(page.getByText(`Does the browser test work ${tag}?`)).toBeVisible();
    await page.goto("/contact");
    await expect(page.getByText(`Does the browser test work ${tag}?`)).toHaveCount(0); // a question about a service is not a general one

    const record = (await (await adminGet(request, "editor", `/services/${svcId}`)).json()).data;
    const { id: _a, updatedAt: _b, ...rest } = record;
    await viaSite(page, "PUT", `/services/${svcId}`, { ...rest, status: "archived" });
    expect((await request.get(`/services/${slug}`)).status()).toBe(404);
  });

  test("an industry links to a service, and the link follows the service when its address changes", async ({ page, context, request }) => {
    await signInAs(context, request, "owner");
    const tag = uniq(); const oldSlug = `e2e-old-${tag}`; const newSlug = `e2e-new-${tag}`;
    const svc = { slug: oldSlug, title: `E2E Linked ${tag}`, summary: "A service that an industry links to.", category: "E2E Category", problem: "A problem to solve here.", solution: "A solution that we offer.", deliverables: ["One"], technologies: [], featured: false, sortOrder: 960, status: "published" };
    const sid = (await (await viaSite(page, "POST", "/services", svc)).json()).data.id;
    const ind = { slug: `e2e-ind-${tag}`, name: `E2E Industry ${tag}`, summary: "An industry made by the browser test.", needs: ["A need"], serviceSlugs: [oldSlug], sortOrder: 960, status: "published" };
    expect((await viaSite(page, "POST", "/industries", ind)).status()).toBe(201);

    await page.goto(`/industries/${ind.slug}`);
    await expect(page.getByRole("link", { name: svc.title })).toHaveAttribute("href", `/services/${oldSlug}`);

    await viaSite(page, "PUT", `/services/${sid}`, { ...svc, slug: newSlug });
    await page.goto(`/industries/${ind.slug}`);
    await expect(page.getByRole("link", { name: svc.title })).toHaveAttribute("href", `/services/${newSlug}`);
    expect((await request.get(`/services/${oldSlug}`)).status()).toBe(404);

    await viaSite(page, "PUT", `/services/${sid}`, { ...svc, slug: newSlug, status: "archived" });
    await page.goto(`/industries/${ind.slug}`);
    await expect(page.getByRole("link", { name: svc.title })).toHaveCount(0);
  });

  test("a technology appears in its group on the home page, and leaves when archived", async ({ page, context, request }) => {
    await signInAs(context, request, "editor");
    const tag = uniq(); const name = `E2ETech${tag}`;
    await page.goto("/admin/technologies/new");
    await page.getByLabel(/^Technology/).fill(name);
    await page.getByLabel(/^Group/).fill("Frontend");
    await page.getByLabel("Order").fill("500");
    await page.getByLabel("Status").selectOption("published");
    await page.getByRole("button", { name: "Create technology" }).click();
    await expect(page.getByText("Created.")).toBeVisible();
    const editUrl = page.url().split("?")[0];

    await page.goto("/");
    const frontend = page.getByRole("heading", { level: 3, name: "Frontend" }).locator("xpath=following-sibling::p[1]");
    await expect(frontend).toContainText(name);
    await expect(frontend).toContainText("Next.js"); // it joined the existing group

    await page.goto(editUrl);
    await page.getByLabel("Status").selectOption("archived");
    await page.getByRole("button", { name: /^Save/ }).click();
    await expect(page.getByRole("status").filter({ hasText: /^Saved/ })).toBeVisible();
    await page.goto("/");
    await expect(page.getByText(name)).toHaveCount(0);

    // the same name again, differing only in capitals, is refused clearly
    await page.goto("/admin/technologies/new");
    await page.getByLabel(/^Technology/).fill(name.toLowerCase());
    await page.getByLabel(/^Group/).fill("Frontend");
    await page.getByRole("button", { name: "Create technology" }).click();
    await expect(page.getByText(/already in the catalogue/i).first()).toBeVisible();
  });

  test("sales staff cannot manage content, and do not even see the links", async ({ page, context, request }) => {
    await signInAs(context, request, "sales");
    await page.goto("/admin");
    for (const name of ["Services", "Industries", "Questions", "Technology"]) await expect(page.getByRole("link", { name, exact: true })).toHaveCount(0);
    await page.goto("/admin/services");
    await expect(page.getByText(/not have access|forbidden|no access/i).first()).toBeVisible();
    expect((await adminGet(request, "sales", "/services")).status()).toBe(403);
    await page.context().clearCookies();
    await signInAs(context, request, "editor");
    await page.goto("/admin");
    for (const name of ["Services", "Industries", "Questions", "Technology"]) await expect(page.getByRole("link", { name, exact: true })).toBeVisible();
  });

  test("the new admin screens have no serious accessibility problems and work under the Content Security Policy", async ({ page, context, request }) => {
    await signInAs(context, request, "owner");
    const violations = await trackCsp(page);
    for (const path of ["/admin/services", "/admin/services/new", "/admin/industries", "/admin/industries/new", "/admin/faqs", "/admin/faqs/new", "/admin/technologies", "/admin/technologies/new"]) {
      await page.goto(path);
      await page.waitForLoadState("networkidle");
      await expect(page.getByRole("heading", { level: 1 }).first()).toBeVisible();
      const r = await new AxeBuilder({ page: page as never }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
      expect(r.violations.filter((v) => ["serious", "critical"].includes(v.impact ?? "")).map((v) => `${v.id}: ${v.nodes[0]?.target.join(" ")}`), path).toEqual([]);
      expect(await violations(), path).toEqual([]);
    }
  });
});
