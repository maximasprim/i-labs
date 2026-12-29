import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { signInAs, signInClient } from "./helpers";

test("the academy page is accessible and takes a corporate training request", async ({ page }) => {
  await page.goto("/academy");
  const result = await new AxeBuilder({ page }).analyze();
  expect(result.violations.filter((v) => v.impact === "serious" || v.impact === "critical")).toEqual([]);
  await page.getByLabel("Full name").fill("Ann Test");
  await page.getByLabel("Email", { exact: true }).fill("ann@example.test");
  await page.getByLabel("I agree to be contacted about this request.").check();
  await page.getByRole("button", { name: "Send request" }).click();
  await expect(page.getByRole("status")).toContainText("TR-");
});

test("an owner adds a course and a date, and it appears once published", async ({ context, page, request }) => {
  await signInAs(context, request, "owner");
  await page.goto("/admin/academy");
  await page.getByText("New course").click();
  await page.getByLabel("Title").fill("E2E Course");
  await page.getByLabel("Web address (lowercase and hyphens)").fill("e2e-course");
  await page.getByLabel("Summary").fill("A test course.");
  await page.locator('select[name="status"]').last().selectOption("published");
  await page.getByRole("button", { name: "Add course" }).click();
  await expect(page.getByRole("heading", { name: "E2E Course (published)" })).toBeVisible();
  await page.getByLabel("Date and time (Nairobi)").fill("2031-01-01T09:00");
  await page.getByRole("button", { name: "Add date" }).click();
  await expect(page.getByRole("button", { name: /Remove date/ })).toBeVisible();
  await expect(page).toHaveTitle(/Academy/); // the title can be briefly empty while the page refreshes
  const result = await new AxeBuilder({ page }).analyze();
  expect(result.violations.filter((v) => v.impact === "serious" || v.impact === "critical")).toEqual([]);
  await page.goto("/academy");
  await expect(page.getByRole("heading", { name: "E2E Course" })).toBeVisible();
});

test("an enrolled student reads a lesson and marks it complete", async ({ context, page, request }) => {
  await signInAs(context, request, "owner");
  await page.goto("/admin/academy");
  await page.getByText("Add lesson").first().click();
  await page.getByLabel("Lesson title").first().fill("First lesson");
  await page.getByLabel("Lesson text").first().fill("Read this.");
  await page.getByRole("button", { name: "Save lesson" }).first().click();
  await expect(page.getByRole("button", { name: "Delete lesson First lesson" })).toBeVisible();
  await page.getByText("Add question to First lesson").click();
  await page.getByLabel("Question", { exact: true }).fill("Which is right?");
  await page.getByLabel("Answers, one per line (2 to 6)").fill("Wrong\nRight");
  await page.getByLabel("Number of the right answer").fill("2");
  await page.getByRole("button", { name: "Save question" }).click();
  await expect(page.getByRole("button", { name: "Delete question Which is right?" })).toBeVisible();

  await page.getByLabel("Student email").fill("e2e-ca@test.local");
  await page.getByRole("button", { name: "Enrol", exact: true }).click();
  await expect(page.getByText("0 of 1 lessons")).toBeVisible();

  await signInClient(context, request, "ca");
  await page.goto("/portal/learning");
  await page.getByText("First lesson").click();
  await page.getByLabel("Wrong").check();
  await page.getByRole("button", { name: "Mark First lesson complete" }).click();
  await expect(page.getByRole("alert").filter({ hasText: "1 to correct" })).toBeVisible();
  await page.getByLabel("Right", { exact: true }).check();
  await page.getByRole("button", { name: "Mark First lesson complete" }).click();
  await expect(page.getByText("1 of 1 lessons complete")).toBeVisible();
  const result = await new AxeBuilder({ page }).analyze();
  expect(result.violations.filter((v) => v.impact === "serious" || v.impact === "critical")).toEqual([]);
});

// Needs CERTIFICATE_APPROVER_EMAIL=e2e-owner@test.local, and follows the lesson test above.
test("the approver issues a certificate that anyone can check", async ({ context, page, request }) => {
  await signInAs(context, request, "owner");
  await page.goto("/admin/academy");
  await page.getByLabel("Attended").fill("3");
  await page.getByLabel("of classes held").fill("4");
  await page.getByRole("button", { name: /Save attendance/ }).click();
  await page.getByLabel("Name on certificate").fill("Ann Test");
  await page.getByRole("button", { name: "Approve certificate" }).click();
  await page.getByRole("link", { name: "Certificate", exact: true }).click();
  await expect(page.getByText("Approved by Michael Maxwell, CEO")).toBeVisible();
  const result = await new AxeBuilder({ page }).analyze();
  expect(result.violations.filter((v) => v.impact === "serious" || v.impact === "critical")).toEqual([]);
});

test("the payment page is accessible and offers M-Pesa first", async ({ page }) => {
  await page.goto("/pay");
  await expect(page.getByLabel("M-Pesa", { exact: true })).toBeChecked();
  const result = await new AxeBuilder({ page }).analyze();
  expect(result.violations.filter((v) => v.impact === "serious" || v.impact === "critical")).toEqual([]);
  await page.getByLabel("Registration reference").fill("TR-0000000000");
  await page.getByLabel("Email used to register").fill("nobody@example.test");
  await page.getByLabel("M-Pesa phone number").fill("0712345678");
  await page.getByRole("button", { name: "Pay" }).click();
  await expect(page.getByRole("alert").filter({ hasText: "No open registration matches" })).toBeVisible();
});

test("an instructor has a page, and a lesson offers its download", async ({ context, page, request }) => {
  await signInAs(context, request, "owner");
  await page.goto("/admin/academy");
  await page.getByText("Edit course").first().click();
  await page.getByLabel("Instructor", { exact: true }).first().fill("Jane Doe");
  await page.getByRole("button", { name: "Save course" }).first().click();
  await page.getByText("Add lesson").first().click();
  await page.getByLabel("Lesson title").first().fill("Reading");
  await page.getByLabel("Lesson text").first().fill("See the file.");
  await page.getByLabel("Download link (optional, https)").first().fill("https://example.com/notes.pdf");
  await page.getByRole("button", { name: "Save lesson" }).first().click();
  await expect(page.getByRole("button", { name: "Delete lesson Reading" })).toBeVisible();
  await page.getByLabel("Student email").fill("e2e-ca@test.local");
  await page.getByRole("button", { name: "Enrol", exact: true }).click();

  await page.goto("/academy");
  await page.getByRole("link", { name: "Jane Doe" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Jane Doe" })).toBeVisible();
  const result = await new AxeBuilder({ page }).analyze();
  expect(result.violations.filter((v) => v.impact === "serious" || v.impact === "critical")).toEqual([]);

  await signInClient(context, request, "ca");
  await page.goto("/portal/learning");
  await page.getByText("Reading", { exact: true }).click();
  await expect(page.getByRole("link", { name: "Download the material for Reading" })).toHaveAttribute("href", "https://example.com/notes.pdf");
});
