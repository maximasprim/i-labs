import { expect, test } from "@playwright/test";
import { signInAs, signInClient } from "./helpers";

// A phone is where many clients will check in. Nothing may scroll sideways, and the main action must be easy to hit.
test.describe("portal on a phone", () => {
  test("the project list and a project fit the screen, and Approve is a comfortable target", async ({ page, context, request }) => {
    await signInClient(context, request, "ca");
    await page.goto("/portal");
    await expect(page.getByRole("heading", { level: 1, name: "Your projects" })).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
    await page.getByRole("link", { name: /E2E Website Rebuild/ }).click();
    await expect(page.getByRole("heading", { level: 1, name: "E2E Website Rebuild" })).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
    const approve = page.getByRole("button", { name: "Approve E2E Design sign-off" });
    const box = await approve.boundingBox();
    expect(box!.height).toBeGreaterThanOrEqual(36);
    await approve.click();
    await expect(page.getByRole("button", { name: "Confirm approval" })).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
  });

  test("sign in, sign up and the invitation page fit the screen", async ({ page }) => {
    for (const path of ["/portal/login", "/portal/signup", "/portal/accept?token=garbage-token-garbage-token-123"]) {
      await page.goto(path);
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth), path).toBe(true);
    }
  });

  test("the staff screens fit too: the people table scrolls inside itself, not the page", async ({ page, context, request }) => {
    await signInAs(context, request, "pm");
    await page.goto("/admin/clients");
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
    await page.getByRole("link", { name: "E2E Client A" }).click();
    await expect(page.getByRole("heading", { level: 1, name: "E2E Client A" })).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
  });
});
