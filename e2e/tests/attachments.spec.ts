import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { adminGet, signInAs, watch } from "./helpers";

// The stack started by e2e/scripts/start-stack.sh has file attachments switched on (local storage in /tmp/primus-e2e/uploads).
// NOTE: these browser tests were written in a sandbox where no browser could be installed, so they have not been run there.
// The same journey was verified over HTTP by e2e/scripts/attachments-chain.py. Run these with e2e/scripts/run-local.sh.

const unique = () => `${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`;
const PDF = Buffer.from("%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\ntrailer\n<< /Root 1 0 R >>\n%%EOF\n");
const pdf = (name = "brief.pdf") => ({ name, mimeType: "application/pdf", buffer: PDF });

async function fillAndSend(page: import("@playwright/test").Page, tag: string) {
  await page.getByLabel("Full name").fill(`E2E Attach ${tag}`);
  await page.getByLabel("Business email").fill(`e2e-attach-${tag}@example.com`);
  await page.getByLabel("What do you want to achieve?").fill("We need a secure patient portal with appointment booking and document sharing for our clinics.");
  await page.getByRole("checkbox").check();
  await page.getByRole("button", { name: "Send inquiry" }).click();
}

async function leadFor(request: import("@playwright/test").APIRequestContext, tag: string) {
  const list = await (await adminGet(request, "sales", `/leads?q=e2e-attach-${tag}`)).json();
  expect(list.data).toHaveLength(1);
  const detail = await (await adminGet(request, "sales", `/leads/${list.data[0].id}`)).json();
  return detail.data as { id: string; attachments: { id: string; name: string; kind: string }[] };
}

test.describe("file attachments on the project form", () => {
  test("the picker is offered, labelled, and states the limits", async ({ page }) => {
    await page.goto("/start-a-project");
    const picker = page.getByLabel("Attachments (optional)");
    await expect(picker).toBeVisible();
    await expect(picker).toHaveAttribute("multiple", "");
    await expect(page.getByText(/up to 3 files, 4 MB each/i)).toBeVisible();
    await expect(page.getByText(/only our team can open your files/i)).toBeVisible();
  });

  test("an attached file travels with the inquiry and shows up on the lead", async ({ page, request }) => {
    const problems = watch(page);
    const tag = unique();
    await page.goto("/start-a-project");
    await page.getByLabel("Attachments (optional)").setInputFiles(pdf("Project brief.pdf"));
    await expect(page.getByText("Attached", { exact: true })).toBeVisible();
    await expect(page.getByRole("status").filter({ hasText: "Project brief.pdf attached." })).toHaveCount(1);
    await fillAndSend(page, tag);
    await expect(page.getByRole("heading", { name: "Inquiry received" })).toBeVisible();
    const lead = await leadFor(request, tag);
    expect(lead.attachments).toHaveLength(1);
    expect(lead.attachments[0]).toMatchObject({ name: "Project brief.pdf", kind: "pdf" });
    expect(problems).toEqual([]);
  });

  test("a file that is not what it claims is refused in plain words, and the inquiry can still be sent without it", async ({ page, request }) => {
    const tag = unique();
    await page.goto("/start-a-project");
    await page.getByLabel("Attachments (optional)").setInputFiles({ name: "invoice.pdf", mimeType: "application/pdf", buffer: Buffer.from("MZ\x90\x00 a program, not a pdf") });
    await expect(page.getByRole("list", { name: "Files to attach" }).getByText(/not accepted/i)).toBeVisible();
    await fillAndSend(page, tag);
    await expect(page.getByRole("heading", { name: "Inquiry received" })).toBeVisible();
    expect((await leadFor(request, tag)).attachments).toHaveLength(0);
  });

  test("a removed file is not sent", async ({ page, request }) => {
    const tag = unique();
    await page.goto("/start-a-project");
    await page.getByLabel("Attachments (optional)").setInputFiles(pdf("remove-me.pdf"));
    await expect(page.getByText("Attached", { exact: true })).toBeVisible();
    await page.getByRole("button", { name: "Remove remove-me.pdf" }).click();
    await expect(page.getByRole("list", { name: "Files to attach" })).toHaveCount(0);
    await fillAndSend(page, tag);
    await expect(page.getByRole("heading", { name: "Inquiry received" })).toBeVisible();
    expect((await leadFor(request, tag)).attachments).toHaveLength(0);
  });

  test("files over the limit and the wrong type are explained before anything is sent", async ({ page }) => {
    let uploads = 0;
    page.on("request", (r) => { if (r.method() === "POST" && r.url().endsWith("/api/uploads")) uploads++; });
    await page.goto("/start-a-project");
    const picker = page.getByLabel("Attachments (optional)");
    await picker.setInputFiles({ name: "huge.pdf", mimeType: "application/pdf", buffer: Buffer.alloc(5 * 1024 * 1024) });
    await expect(page.getByText("That file is larger than 4 MB.")).toBeVisible();
    await picker.setInputFiles({ name: "tool.exe", mimeType: "application/octet-stream", buffer: Buffer.from("MZ") });
    await expect(page.getByText(/cannot be attached/i)).toBeVisible();
    expect(uploads).toBe(0);
  });

  test("it can be used with the keyboard and passes the automated accessibility checks", async ({ page }) => {
    await page.goto("/start-a-project");
    await page.getByLabel("Attachments (optional)").setInputFiles(pdf());
    await expect(page.getByText("Attached", { exact: true })).toBeVisible();
    await page.getByLabel("Attachments (optional)").focus();
    await page.keyboard.press("Tab");
    await expect(page.getByRole("button", { name: "Remove brief.pdf" })).toBeFocused();
    const results = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"]).analyze();
    expect(results.violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(" ")).join(", ")}`)).toEqual([]);
  });
});

test.describe("staff handling of attached files", () => {
  async function leadWithFile(page: import("@playwright/test").Page, request: import("@playwright/test").APIRequestContext) {
    const tag = unique();
    await page.goto("/start-a-project");
    await page.getByLabel("Attachments (optional)").setInputFiles(pdf("Project brief.pdf"));
    await expect(page.getByText("Attached", { exact: true })).toBeVisible();
    await fillAndSend(page, tag);
    await expect(page.getByRole("heading", { name: "Inquiry received" })).toBeVisible();
    return leadFor(request, tag);
  }

  test("sales can download the exact file but cannot erase it; the download is a plain file and is recorded", async ({ page, context, request }) => {
    const lead = await leadWithFile(page, request);
    await signInAs(context, request, "sales");
    await page.goto(`/admin/leads/${lead.id}`);
    await expect(page.getByRole("heading", { name: "Attached files" })).toBeVisible();
    await expect(page.getByText("Project brief.pdf")).toBeVisible();
    await expect(page.getByRole("button", { name: /^Erase/ })).toHaveCount(0);
    const [download] = await Promise.all([page.waitForEvent("download"), page.getByRole("link", { name: "Download Project brief.pdf" }).click()]);
    expect(download.suggestedFilename()).toBe("Project brief.pdf");
    const stream = await download.createReadStream();
    const chunks: Buffer[] = [];
    for await (const c of stream) chunks.push(c as Buffer);
    expect(Buffer.concat(chunks).equals(PDF)).toBe(true);
    // The response itself: a download that cannot run, and recorded on the lead.
    const res = await context.request.get(`/api/admin/uploads/${lead.attachments[0].id}/download`);
    expect(res.headers()["content-security-policy"]).toBe("default-src 'none'; sandbox");
    expect(res.headers()["x-content-type-options"]).toBe("nosniff");
    expect(res.headers()["content-disposition"]).toMatch(/^attachment/);
    const detail = await (await adminGet(request, "sales", `/leads/${lead.id}`)).json();
    expect(detail.data.activity.filter((a: { action: string }) => a.action === "attachment.downloaded").length).toBeGreaterThanOrEqual(2);
  });

  test("an admin erases a file after confirming, and it is gone", async ({ page, context, request }) => {
    const lead = await leadWithFile(page, request);
    await signInAs(context, request, "admin");
    await page.goto(`/admin/leads/${lead.id}`);
    await page.getByRole("button", { name: "Erase Project brief.pdf" }).click();
    await expect(page.getByRole("group", { name: "Confirm erasing Project brief.pdf" })).toBeVisible();
    await page.getByRole("button", { name: "Keep it" }).click();
    await expect(page.getByText("Project brief.pdf")).toBeVisible();
    await page.getByRole("button", { name: "Erase Project brief.pdf" }).click();
    await page.getByRole("button", { name: "Yes, erase it" }).click();
    await expect(page.getByRole("heading", { name: "Attached files" })).toHaveCount(0);
    const res = await context.request.get(`/api/admin/uploads/${lead.attachments[0].id}/download`);
    expect(res.status()).toBe(404);
  });
});
