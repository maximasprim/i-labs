import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { signInAs } from "./helpers";

test("an owner reads the business report", async ({ context, page, request }) => {
  await signInAs(context, request, "owner");
  await page.goto("/admin/business");
  await expect(page.getByRole("row")).toHaveCount(13);
  await expect(page.getByRole("link", { name: /Download as a spreadsheet/ })).toBeVisible();
  const result = await new AxeBuilder({ page }).analyze();
  expect(result.violations.filter((v) => v.impact === "serious" || v.impact === "critical")).toEqual([]);
});
