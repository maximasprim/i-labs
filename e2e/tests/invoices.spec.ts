import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { portalGet, signInAs, signInClient } from "./helpers";

test("an owner issues an invoice and the client sees it", async ({ context, page, request }) => {
  const projects = (await (await portalGet(request, "ca", "/projects")).json()).data as { id: string; name: string }[];
  const id = projects.find((p) => p.name === "E2E Website Rebuild")!.id;
  await signInAs(context, request, "owner");
  await page.goto(`/admin/clients/projects/${id}`);
  await page.getByLabel("Invoice for").fill("Design phase");
  await page.getByLabel("Amount in KES").fill("5000");
  await page.getByLabel("Payment due date").fill("2031-01-31");
  await page.getByRole("button", { name: "Issue invoice" }).click();
  await expect(page.getByText("KES 5,000, Design phase")).toBeVisible();

  await signInClient(context, request, "ca");
  await page.goto(`/portal/projects/${id}`);
  await expect(page.getByText(/INV-\d{4}-\d+: KES 5,000/)).toBeVisible();
  const result = await new AxeBuilder({ page }).analyze();
  expect(result.violations.filter((v) => v.impact === "serious" || v.impact === "critical")).toEqual([]);
});
