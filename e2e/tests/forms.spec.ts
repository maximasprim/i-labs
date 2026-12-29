import { expect, test } from "@playwright/test";
import { adminGet, watch } from "./helpers";

const unique = () => `${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`;

test.describe("project inquiry form", () => {
  test("empty submission shows clear errors, marks the fields, and moves focus to the first problem", async ({ page }) => {
    await page.goto("/start-a-project");
    await page.getByRole("button", { name: "Send inquiry" }).click();
    const alerts = page.getByRole("alert");
    await expect(alerts.first()).toBeVisible();
    expect(await alerts.count()).toBeGreaterThanOrEqual(3); // name, email, description or consent
    await expect(page.getByLabel("Full name")).toHaveAttribute("aria-invalid", "true");
    await expect(page.getByLabel("Full name")).toBeFocused();
    await expect(page.getByText("Inquiry received")).toHaveCount(0);
  });

  test("a wrong email is explained next to the field and nothing is sent", async ({ page }) => {
    let posted = 0;
    page.on("request", (r) => { if (r.method() === "POST" && r.url().includes("/inquir")) posted++; });
    await page.goto("/start-a-project");
    await page.getByLabel("Full name").fill("Test Person");
    await page.getByLabel("Business email").fill("not-an-email");
    await page.getByLabel("What do you want to achieve?").fill("We need a portal for our clinic so patients can book visits online.");
    await page.getByRole("checkbox").check();
    await page.getByRole("button", { name: "Send inquiry" }).click();
    await expect(page.locator("#err-email")).toBeVisible();
    await expect(page.getByLabel("Business email")).toHaveAttribute("aria-invalid", "true");
    expect(posted).toBe(0);
  });

  test("a valid inquiry gets a reference number and really lands in the lead system", async ({ page, request }) => {
    const problems = watch(page);
    const tag = unique();
    await page.goto("/start-a-project?service=ai-ml");
    await expect(page.getByLabel("Service needed")).toHaveValue("ai-ml"); // the link from the explorer pre-selects it
    await page.getByLabel("Full name").fill(`E2E Tester ${tag}`);
    await page.getByLabel("Business email").fill(`e2e-${tag}@example.com`);
    await page.getByLabel("Company or organization").fill("E2E Clinic Ltd");
    await page.getByLabel("What do you want to achieve?").fill("We need a secure patient portal with appointment booking and document sharing for our clinics.");
    await page.getByRole("checkbox").check();
    await page.getByRole("button", { name: "Send inquiry" }).click();
    await expect(page.getByRole("heading", { name: "Inquiry received" })).toBeVisible();
    const reference = (await page.locator("[role=status] strong").first().textContent())?.trim() ?? "";
    expect(reference).toMatch(/^[A-Z0-9-]{6,}$/);

    const res = await adminGet(request, "sales", `/leads?q=${encodeURIComponent(reference)}`);
    expect(res.ok()).toBeTruthy();
    const leads = (await res.json()).data as { reference: string; email: string; serviceSlug: string; status: string }[];
    expect(leads).toHaveLength(1);
    expect(leads[0]).toMatchObject({ reference, email: `e2e-${tag}@example.com`, serviceSlug: "ai-ml", status: "new" });
    expect(problems).toEqual([]);
  });

  test("if the hidden anti-spam field gets filled, nothing is sent and the person is told, not left with a dead button", async ({ page, request }) => {
    const tag = unique();
    let posted = 0;
    page.on("request", (r) => { if (r.method() === "POST" && r.url().includes("/api/inquiries")) posted++; });
    await page.goto("/start-a-project");
    await page.getByLabel("Full name").fill(`Bot ${tag}`);
    await page.getByLabel("Business email").fill(`bot-${tag}@example.com`);
    await page.getByLabel("What do you want to achieve?").fill("Buy cheap watches now, click here for amazing deals on everything.");
    await page.getByRole("checkbox").check();
    // The field is hidden from people. A bot fills every field it finds, so do the same.
    await page.locator('input[name="website"]').fill("http://spam.example", { force: true });
    await page.getByRole("button", { name: "Send inquiry" }).click();
    await expect(page.getByRole("alert").filter({ hasText: /refresh the page/i })).toBeVisible();
    await expect(page.getByText("Inquiry received")).toHaveCount(0);
    expect(posted).toBe(0);
    const res = await adminGet(request, "owner", `/leads?q=${encodeURIComponent(`bot-${tag}@example.com`)}`);
    expect((await res.json()).data).toHaveLength(0);
  });

  test("a bot posting straight to the API is told it worked, and nothing is stored", async ({ request }) => {
    const tag = unique();
    const res = await request.post("http://localhost:8080/api/v1/inquiries", {
      data: { fullName: `Bot ${tag}`, email: `api-bot-${tag}@example.com`, description: "Buy cheap watches now, click here for amazing deals on everything.", consent: true, website: "http://spam.example" },
    });
    expect(res.status()).toBeLessThan(300);
    expect((await res.json()).data.reference).toBeTruthy();
    const list = await adminGet(request, "owner", `/leads?q=${encodeURIComponent(`api-bot-${tag}@example.com`)}`);
    expect((await list.json()).data).toHaveLength(0);
  });

  test("the form can be completed with the keyboard alone", async ({ page }) => {
    await page.goto("/start-a-project");
    await page.getByLabel("Full name").focus();
    await page.keyboard.type("Keyboard User");
    await page.keyboard.press("Tab");
    await page.keyboard.type("keyboard@example.com");
    await expect(page.getByLabel("Business email")).toHaveValue("keyboard@example.com");
    await page.getByRole("checkbox").focus();
    await page.keyboard.press("Space");
    await expect(page.getByRole("checkbox")).toBeChecked();
  });
});
