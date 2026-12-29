import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";
import { signInAs, signInClient } from "./helpers";

// Phase 3b: the client portal screens, on the real stack (Go API, Postgres, production website).
// Seeded: client A (ca approver, cm member) has "E2E Website Rebuild"; client B (cb) has "E2E Other Client Project".

async function serious(page: Page) {
  const r = await new AxeBuilder({ page: page as never }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
  return r.violations.filter((v) => ["serious", "critical"].includes(v.impact ?? "")).map((v) => `${v.id} x${v.nodes.length}: ${v.nodes[0]?.target.join(" ")}`);
}

test.describe("the journey: staff set up a client, the invited person joins and approves", () => {
  test.describe.configure({ mode: "serial" });
  const tag = Date.now().toString(36);
  const org = `E2E Journey Org ${tag}`;
  let inviteLink = "";
  let projectUrl = "";

  test("a project manager adds the organization, project, milestones and updates", async ({ page, context, request }) => {
    await signInAs(context, request, "pm");
    await page.goto("/admin");
    await page.getByRole("navigation", { name: "Admin" }).getByRole("link", { name: "Clients" }).click();
    await expect(page.getByRole("heading", { level: 1, name: "Clients" })).toBeVisible();
    await page.getByLabel("New client organization").fill(org);
    await page.getByRole("button", { name: "Add organization" }).click();
    await expect(page.getByRole("heading", { level: 1, name: org })).toBeVisible();

    await page.getByText("Add a project").click();
    await page.getByLabel("Project name").fill("Journey Project");
    await page.getByLabel("Project manager").selectOption({ label: "E2E project manager" });
    await page.getByRole("button", { name: "Create project" }).click();
    await expect(page.getByRole("heading", { level: 1, name: "Journey Project" })).toBeVisible();
    projectUrl = page.url();

    const addMs = page.getByRole("form", { name: "Add a milestone" });
    await addMs.getByLabel("Title").fill("Journey sign-off");
    await addMs.getByLabel("The client must approve this milestone").check();
    await addMs.getByLabel("Status").selectOption({ label: "Awaiting client approval" });
    await addMs.getByRole("button", { name: "Add milestone" }).click();
    await expect(page.getByRole("heading", { level: 3, name: "Journey sign-off" })).toBeVisible();
    await addMs.getByLabel("Title").fill("Journey build");
    await addMs.getByRole("button", { name: "Add milestone" }).click();
    await expect(page.getByRole("heading", { level: 3, name: "Journey build" })).toBeVisible();

    const compose = page.getByRole("form", { name: "Write a progress update" });
    await compose.getByLabel("Title").fill("Journey kickoff");
    await compose.getByLabel("Update").fill("We held the kickoff meeting.");
    await compose.getByRole("button", { name: "Publish now" }).click();
    await expect(page.getByRole("heading", { level: 3, name: "Journey kickoff" })).toBeVisible();
    await compose.getByLabel("Title").fill("Journey secret draft");
    await compose.getByLabel("Update").fill("JOURNEY-DRAFT-TEXT not for the client yet.");
    await compose.getByRole("button", { name: "Save as draft" }).click();
    await expect(page.getByText("Draft: not visible to the client")).toBeVisible();
  });

  test("they invite someone and are shown the link once", async ({ page, context, request }) => {
    await signInAs(context, request, "pm");
    await page.goto(projectUrl);
    await page.getByRole("link", { name: org }).click();
    await page.getByLabel("Invite by email").fill("e2e-cnew@test.local");
    await page.getByLabel("Role", { exact: true }).selectOption("approver");
    await page.getByRole("button", { name: "Send invitation" }).click();
    const link = page.getByLabel("Invitation link");
    await expect(link).toBeVisible();
    inviteLink = await link.inputValue();
    expect(inviteLink).toMatch(/\/portal\/accept\?token=[A-Za-z0-9_-]{30,}/);
    await expect(page.getByText(/shown only now and cannot be looked up again/)).toBeVisible();
    // The invitation is listed as waiting, and the secret appears nowhere on the page after a reload.
    await page.reload();
    await expect(page.getByText("e2e-cnew@test.local").first()).toBeVisible();
    expect(await page.content()).not.toContain(inviteLink.split("token=")[1]);
  });

  test("the invited person opens the link, signs in, joins, and sees their project without the draft", async ({ browser, request }) => {
    const ctx = await browser.newContext(); // a brand new visitor with no cookies
    const page = await ctx.newPage();
    const invitePath = inviteLink.replace(/^https?:\/\/[^/]+/, "");
    await page.goto(invitePath);
    await expect(page.getByRole("heading", { level: 1, name: `Join ${org}` })).toBeVisible();
    await expect(page.getByText(/invited as.*approver/)).toBeVisible();
    await expect(page.getByText("e2e-cnew@test.local").first()).toBeVisible();
    // Signed out, they are offered sign-in and sign-up that both return to this very invitation.
    const back = encodeURIComponent(invitePath);
    await expect(page.getByRole("link", { name: "Sign in" })).toHaveAttribute("href", `/portal/login?next=${back}`);
    await expect(page.getByRole("link", { name: "Create an account" })).toHaveAttribute("href", `/portal/signup?next=${back}`);
    await expect(page.getByLabel("Your name")).toHaveCount(0); // no way to join without signing in first

    // This build has no Supabase, so the sign-in itself is stood in for by a session, exactly as the staff tests do.
    await signInClient(ctx, request, "cnew");
    await page.reload();
    await page.getByLabel("Your name").fill("Cleo Journey");
    await page.getByRole("button", { name: `Join ${org}` }).click();
    await expect(page.getByRole("heading", { level: 1, name: "Your projects" })).toBeVisible();
    await expect(page.getByText(/Cleo Journey · .*Journey Org/)).toBeVisible();
    await page.getByRole("link", { name: /Journey Project/ }).click();
    await expect(page.getByRole("heading", { level: 1, name: "Journey Project" })).toBeVisible();
    await expect(page.getByRole("heading", { level: 3, name: "Journey kickoff" })).toBeVisible();
    expect(await page.content()).not.toContain("JOURNEY-DRAFT-TEXT");
    expect(await page.content()).not.toContain("Journey secret draft");
    await expect(page.getByText("Waiting for your approval")).toBeVisible();
    await ctx.storageState({ path: "test-results/journey-client.json" });
    await ctx.close();
  });

  test("the approver approves with a comment, and it becomes a locked record", async ({ browser, page, context, request }) => {
    const ctx = await browser.newContext({ storageState: "test-results/journey-client.json" });
    const cp = await ctx.newPage();
    await cp.goto(projectUrl.replace("/admin/clients/projects/", "/portal/projects/"));
    await cp.getByRole("button", { name: "Approve Journey sign-off" }).click();
    await expect(cp.getByText(/recorded against your name and cannot be undone/)).toBeVisible();
    await cp.getByLabel("Comment (optional)").fill("Looks good to us.");
    await cp.getByRole("button", { name: "Confirm approval" }).click();
    await expect(cp.getByText(/Approved by.*Cleo Journey.*Looks good to us\./)).toBeVisible();
    await expect(cp.getByRole("button", { name: /Approve/ })).toHaveCount(0);
    await ctx.close();

    // Staff now see a record they cannot change.
    await signInAs(context, request, "pm");
    await page.goto(projectUrl);
    const item = page.getByRole("listitem").filter({ has: page.getByRole("heading", { name: "Journey sign-off" }) });
    await expect(item.getByText(/Approved by.*Cleo Journey.*cannot be changed or deleted/)).toBeVisible();
    await expect(item.getByRole("button", { name: /Edit|Delete/ })).toHaveCount(0);
    await expect(page.getByText(/1 of 2 milestones complete/)).toBeVisible();
  });

  test("another client cannot open it, and staff can take access away at once", async ({ browser, page, context, request }) => {
    const other = await browser.newContext();
    await signInClient(other, request, "ca");
    const op = await other.newPage();
    const res = await op.goto(projectUrl.replace("/admin/clients/projects/", "/portal/projects/"));
    expect(res?.status()).toBe(404);
    await op.goto("/portal");
    await expect(op.getByRole("link", { name: /Journey Project/ })).toHaveCount(0);
    await other.close();

    await signInAs(context, request, "pm");
    await page.goto(projectUrl);
    await page.getByRole("link", { name: org }).click();
    await page.getByRole("button", { name: "Remove access for Cleo Journey" }).click();
    await expect(page.getByText("Removed")).toBeVisible();

    const ctx = await browser.newContext({ storageState: "test-results/journey-client.json" });
    const cp = await ctx.newPage();
    await cp.goto("/portal");
    await expect(cp.getByRole("heading", { level: 1, name: "You are not linked to a project yet" })).toBeVisible();
    await ctx.close();
  });
});

test.describe("signing in and out", () => {
  test("the sign-in page explains itself, and a signed-out visit is sent there and back", async ({ page }) => {
    await page.goto("/portal/projects/00000000-0000-0000-0000-000000000000");
    await expect(page).toHaveURL(/\/portal\/login\?next=%2Fportal%2Fprojects%2F/);
    await expect(page.getByRole("heading", { level: 1, name: "Client sign in" })).toBeVisible();
    await expect(page.getByLabel("Email")).toBeVisible();
    await expect(page.getByLabel("Password")).toBeVisible();
    await expect(page.getByRole("link", { name: "Create your account" })).toBeVisible();
  });

  test("with no sign-in service configured, it says so plainly rather than failing silently", async ({ page }) => {
    await page.goto("/portal/login");
    await page.getByLabel("Email").fill("someone@test.local");
    await page.getByLabel("Password").fill("whatever-password");
    await page.getByRole("button", { name: "Sign in" }).click();
    await expect(page.locator("main").getByRole("alert")).toHaveText("Sign-in is not configured for this environment.");
    await expect(page).toHaveURL(/\/portal\/login\?error=config/);
  });

  test("a signed-in client sees who they are, and sign-out ends the session", async ({ page, context, request }) => {
    await signInClient(context, request, "ca");
    await page.goto("/portal");
    await expect(page.getByRole("heading", { level: 1, name: "Your projects" })).toBeVisible();
    await expect(page.getByText(/Alex Approver · E2E Client A · Approver/)).toBeVisible();
    await expect(page.getByRole("link", { name: /E2E Website Rebuild/ })).toBeVisible();
    await expect(page.getByRole("link", { name: /E2E Other Client Project/ })).toHaveCount(0);
    await page.getByRole("button", { name: "Sign out" }).click();
    await expect(page.getByRole("heading", { level: 1, name: "Client sign in" })).toBeVisible();
    await page.goto("/portal");
    await expect(page).toHaveURL(/\/portal\/login/);
  });

  test("an invalid invitation says so without saying why", async ({ page }) => {
    await page.goto("/portal/accept?token=not-a-real-invitation-secret-123456789");
    await expect(page.getByRole("heading", { level: 1, name: "This invitation is not valid" })).toBeVisible();
    await page.goto("/portal/accept");
    await expect(page.getByRole("heading", { level: 1, name: "This invitation is not valid" })).toBeVisible();
  });

  test("a client session opens nothing in the admin area, and a staff session opens nothing in the portal", async ({ browser, request }) => {
    const c = await browser.newContext();
    await signInClient(c, request, "ca");
    const cp = await c.newPage();
    await cp.goto("/admin");
    await expect(cp).toHaveURL(/\/admin\/login/);
    await c.close();
    const s = await browser.newContext();
    await signInAs(s, request, "owner");
    const sp = await s.newPage();
    await sp.goto("/portal");
    await expect(sp).toHaveURL(/\/portal\/login/);
    await s.close();
  });
});

test.describe("privacy and security", () => {
  test("portal pages are private: not indexed, not cached, and keep the invitation secret from other sites", async ({ page, context, request }) => {
    await signInClient(context, request, "ca");
    for (const path of ["/portal", "/portal/login", "/portal/accept?token=SECRET-TOKEN-VALUE-123456"]) {
      const res = await page.goto(path);
      const h = res!.headers();
      expect(h["x-robots-tag"], path).toBe("noindex, nofollow");
      expect(h["cache-control"], path).toBe("no-store");
      expect(h["referrer-policy"], path).toBe("same-origin");
    }
    expect(await (await request.get("/robots.txt")).text()).toMatch(/Disallow: \/portal/);
    await page.goto("/portal");
    await expect(page.locator('meta[name="robots"]')).toHaveAttribute("content", /noindex/);
  });

  test("the portal is never in the sitemap", async ({ request }) => {
    expect(await (await request.get("/sitemap.xml")).text()).not.toContain("/portal");
  });
});

test.describe("accessibility in both themes", () => {
  for (const scheme of ["light", "dark"] as const) {
    test(`client pages have no serious or critical issues (${scheme})`, async ({ browser, request }) => {
      const ctx = await browser.newContext({ colorScheme: scheme });
      const page = await ctx.newPage();
      for (const path of ["/portal/login", "/portal/signup", "/portal/accept?token=garbage-token-garbage-token-123"]) {
        await page.goto(path); await page.waitForLoadState("networkidle");
        expect(await serious(page), `${scheme} ${path}`).toEqual([]);
      }
      await signInClient(ctx, request, "ca");
      await page.goto("/portal"); await page.waitForLoadState("networkidle");
      expect(await serious(page), `${scheme} /portal`).toEqual([]);
      await page.getByRole("link", { name: /E2E Website Rebuild/ }).click();
      await expect(page.getByRole("heading", { level: 1, name: "E2E Website Rebuild" })).toBeVisible();
      expect(await serious(page), `${scheme} project`).toEqual([]);
      await page.getByRole("button", { name: "Approve E2E Design sign-off" }).click(); // the open approval form
      expect(await serious(page), `${scheme} project with the approval form open`).toEqual([]);
      await ctx.close();
    });

    test(`staff client screens have no serious or critical issues (${scheme})`, async ({ browser, request }) => {
      const ctx = await browser.newContext({ colorScheme: scheme });
      const page = await ctx.newPage();
      await signInAs(ctx, request, "pm");
      await page.goto("/admin/clients"); await page.waitForLoadState("networkidle");
      expect(await serious(page), `${scheme} clients`).toEqual([]);
      await page.getByRole("link", { name: "E2E Client A" }).click();
      await expect(page.getByRole("heading", { level: 1, name: "E2E Client A" })).toBeVisible();
      expect(await serious(page), `${scheme} organization`).toEqual([]);
      await page.getByRole("link", { name: "E2E Website Rebuild" }).click();
      await expect(page.getByRole("heading", { level: 1, name: "E2E Website Rebuild" })).toBeVisible();
      expect(await serious(page), `${scheme} project editor`).toEqual([]);
      await ctx.close();
    });
  }
});
