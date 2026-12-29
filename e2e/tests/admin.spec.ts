import { expect, test } from "@playwright/test";
import { adminGet, API, chatOnce, signInAs, staffToken, trackCsp } from "./helpers";

test.describe("admin area", () => {
  test("signed-out visitors are sent to the login page and the admin API refuses them", async ({ page, request }) => {
    await page.goto("/admin/leads");
    await expect(page).toHaveURL(/\/admin\/login/);
    expect((await request.get("/api/admin/leads")).status()).toBe(401);
    expect((await request.get(`${API}/api/v1/admin/leads`)).status()).toBe(401);
    expect((await request.get(`${API}/api/v1/admin/conversations`)).status()).toBe(401);
  });

  test("a garbage or forged session cookie gets no access", async ({ page, context }) => {
    await context.addCookies([{ name: "pm_session", value: "not.a.real.token", domain: "localhost", path: "/" }]);
    await page.goto("/admin/leads");
    await expect(page).toHaveURL(/\/admin\/login/);
  });

  test("sales staff can work with leads but see no team management", async ({ page, context, request }) => {
    await signInAs(context, request, "sales");
    await page.goto("/admin");
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    await page.goto("/admin/leads");
    await expect(page.getByRole("heading", { name: /leads/i }).first()).toBeVisible();
    await page.goto("/admin/team");
    await expect(page.getByText(/not have access|forbidden|no access/i).first()).toBeVisible();
  });

  test("editors cannot read saved conversations", async ({ page, context, request }) => {
    await signInAs(context, request, "editor");
    await page.goto("/admin/conversations");
    await expect(page.getByText(/not have access|forbidden|no access/i).first()).toBeVisible();
    expect((await adminGet(request, "editor", "/conversations")).status()).toBe(403);
  });

  test("the proxy refuses a state-changing request that lacks the anti-forgery header", async ({ context, request }) => {
    await signInAs(context, request, "owner");
    const cookies = await context.cookies();
    const token = cookies.find((c) => c.name === "pm_session")!.value;
    const res = await request.post("/api/admin/conversations/00000000-0000-0000-0000-000000000000/erase", { headers: { cookie: `pm_session=${token}`, origin: "http://evil.example" }, data: {} });
    expect(res.status()).toBeGreaterThanOrEqual(400);
    expect(res.status()).not.toBe(404); // refused before it ever reached the API
  });

  test("an owner can erase a saved conversation from the page, after confirming", async ({ page, context, request }) => {
    const marker = `er${Date.now().toString(36)}`;
    await chatOnce(request, `${marker} we want a patient portal`);
    await signInAs(context, request, "owner");
    await page.goto(`/admin/conversations?q=${marker}`);
    await page.getByRole("link", { name: new RegExp(marker) }).click();
    await page.getByRole("button", { name: "Erase this conversation" }).click();
    await expect(page.getByText(/cannot be undone/)).toBeVisible();
    await page.getByRole("button", { name: "Yes, erase it" }).click();
    await expect(page).toHaveURL(/\/admin\/conversations$/);
    await page.goto(`/admin/conversations?q=${marker}`);
    await expect(page.getByText(/No saved conversations/)).toBeVisible();
    const token = await staffToken(request, "owner");
    const audit = await request.get(`${API}/api/v1/admin/conversations/summary`, { headers: { Authorization: `Bearer ${token}` } });
    expect(audit.ok()).toBeTruthy();
  });

  test("the admin pages work under the Content Security Policy without any violation", async ({ page, context, request }) => {
    const violations = await trackCsp(page);
    await signInAs(context, request, "owner");
    for (const path of ["/admin", "/admin/leads", "/admin/consultations", "/admin/conversations", "/admin/team"]) {
      await page.goto(path);
      await page.waitForLoadState("networkidle");
      await expect(page.getByRole("heading", { level: 1 }).first()).toBeVisible();
      expect(await violations(), path).toEqual([]);
    }
  });
});
