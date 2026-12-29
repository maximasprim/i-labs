import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { signInAs } from "./helpers";

test("an owner can change the home page wording and hide a section", async ({ context, page, request }) => {
  await signInAs(context, request, "owner");
  await page.goto("/admin/home-page");
  const save = () => page.getByRole("button", { name: "Save home page" }).click();
  await page.getByLabel("Headline", { exact: true }).fill("A test headline");
  await page.getByLabel("How we work").uncheck();
  const result = await new AxeBuilder({ page }).analyze();
  expect(result.violations.filter((v) => v.impact === "serious" || v.impact === "critical")).toEqual([]);
  await save();
  await expect(page.getByRole("status")).toContainText("Saved");
  await expect(async () => {
    await page.goto("/");
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("A test headline", { timeout: 1000 });
  }).toPass({ timeout: 30_000 });
  await expect(page.locator("#process")).toHaveCount(0);
  // Put the page back, so later tests see the built-in wording.
  await page.goto("/admin/home-page");
  await page.getByLabel("Headline", { exact: true }).fill("");
  await page.getByLabel("How we work").check();
  await save();
  await expect(page.getByRole("status")).toContainText("Saved");
});

test("an owner can save open roles", async ({ context, page, request }) => {
  await signInAs(context, request, "owner");
  await page.goto("/admin/careers");
  await page.getByLabel("Roles").fill("Test Engineer | Nairobi | Full time");
  await page.getByRole("button", { name: "Save roles" }).click();
  await expect(page.getByRole("status")).toContainText("Saved");
  const result = await new AxeBuilder({ page }).analyze();
  expect(result.violations.filter((v) => v.impact === "serious" || v.impact === "critical")).toEqual([]);
  await page.getByLabel("Roles").fill("");
  await page.getByRole("button", { name: "Save roles" }).click();
});
