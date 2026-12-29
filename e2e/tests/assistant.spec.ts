import { expect, test } from "@playwright/test";
import { adminGet, chatOnce, signInAs } from "./helpers";

test.describe("AI assistant widget", () => {
  test("opens, discloses that it is AI, answers, and closes with the keyboard returning focus", async ({ page }) => {
    await page.goto("/");
    const launcher = page.getByRole("button", { name: "Ask our assistant" });
    await launcher.click();
    const dialog = page.getByRole("dialog", { name: "PriMus Technology Assistant" });
    await expect(dialog).toBeVisible();
    await expect(dialog.getByText(/AI-generated/i)).toBeVisible();
    await expect(dialog.getByPlaceholder("Describe what you need")).toBeFocused();

    await dialog.getByPlaceholder("Describe what you need").fill("We need a secure client portal for our clinic");
    await dialog.getByRole("button", { name: "Send" }).click();
    await expect(dialog.getByText("We need a secure client portal for our clinic")).toBeVisible();
    await expect(dialog.locator('a[href^="/services/"], a[href^="/insights/"]').first()).toBeVisible({ timeout: 15_000 });

    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
    await expect(launcher).toBeFocused();
  });

  test("tells visitors their chat is being saved, and for how long, because saving is on in this stack", async ({ page }) => {
    await page.goto("/");
    await page.getByRole("button", { name: "Ask our assistant" }).click();
    await expect(page.getByTestId("retention-notice")).toContainText("30 days");
    await page.goto("/privacy");
    await expect(page.getByText(/saved in our database for 30 days/)).toBeVisible();
    await expect(page.getByText(/do not store them in our database/)).toHaveCount(0);
  });

  test("a pricing question is handed to a human, not answered with an invented number", async ({ request }) => {
    const out = await chatOnce(request, "How much does a client portal cost?");
    expect(out.escalate).toBe(true);
    expect(out.mode).toBe("escalated");
    expect(out.reply).not.toMatch(/[$€£]\s?\d|\bKES\s?\d|\d+\s?(USD|EUR|GBP)/i);
  });

  test("related published articles are suggested, drafts never are", async ({ request }) => {
    const res = await request.post("http://localhost:8080/api/v1/assistant/chat", { data: { message: "We need a secure client portal with access control" } });
    const recs = ((await res.json()).data.recommendations as { url: string }[]).map((r) => r.url);
    expect(recs).toContain("/insights/e2e-secure-client-portals");
    expect(recs.join()).not.toContain("hidden-draft");
  });

  test("saved chats keep no contact details, and staff see them as plain text only", async ({ page, context, request }) => {
    const marker = `zq${Date.now().toString(36)}`;
    const first = await chatOnce(request, `${marker} please email jane.doe@clinic.example or call +254 712 345 678 <img src=x onerror="window.__xss=1">`);
    await chatOnce(request, "How much would it cost?", first.sessionId);

    await signInAs(context, request, "sales");
    await page.goto(`/admin/conversations?q=${marker}`);
    const row = page.getByRole("link", { name: new RegExp(marker) });
    await expect(row).toBeVisible();
    await row.click();
    await expect(page.getByRole("heading", { name: "Conversation" })).toBeVisible();
    const body = await page.locator("ol").innerText();
    expect(body).toContain(marker);
    expect(body).not.toContain("@");
    expect(body).not.toContain("712");
    expect(body).toContain("<img"); // shown literally, as text
    await expect(page.locator("ol img")).toHaveCount(0);
    expect(await page.evaluate(() => (window as unknown as { __xss?: number }).__xss)).toBeUndefined();
    await expect(page.getByRole("button", { name: "Erase this conversation" })).toHaveCount(0); // sales cannot erase

    const audit = await adminGet(request, "owner", "/conversations/summary");
    expect(audit.ok()).toBeTruthy();
  });
});
