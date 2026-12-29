import { expect, test } from "@playwright/test";
import { portalGet, signInAs, signInClient } from "./helpers";

// Documents, discussion and change requests, both sides, on the real stack.
test("staff share a file, the client reads, asks for a change, and staff decide", async ({ browser, request }) => {
  const projects = (await (await portalGet(request, "ca", "/projects")).json()).data as { id: string; name: string }[];
  const id = projects.find((p) => p.name === "E2E Website Rebuild")!.id;

  const staffCtx = await browser.newContext(); const clientCtx = await browser.newContext();
  await signInAs(staffCtx, request, "pm"); await signInClient(clientCtx, request, "ca");
  const staff = await staffCtx.newPage(); const client = await clientCtx.newPage();

  await staff.goto(`/admin/clients/projects/${id}`);
  await staff.getByLabel("File").setInputFiles({ name: "plan.txt", mimeType: "text/plain", buffer: Buffer.from("the plan") });
  await staff.getByLabel("Title (optional)").fill("Collab plan");
  await staff.getByLabel("Share with the client now").check();
  await staff.getByRole("button", { name: "Upload" }).click();
  await expect(staff.getByText("Collab plan")).toBeVisible();

  await client.goto(`/portal/projects/${id}`);
  const [download] = await Promise.all([client.waitForEvent("download"), client.getByRole("link", { name: /Download plan/ }).click()]);
  expect(download.suggestedFilename()).toContain("plan");
  await client.getByLabel("New message").fill("Thanks, one question.");
  await client.getByRole("button", { name: "Send message" }).click();
  await client.getByLabel("What should change?").fill("Add a news page");
  await client.getByLabel("Details").fill("We publish monthly.");
  await client.getByRole("button", { name: "Request change" }).click();
  await expect(client.getByText("Add a news page")).toBeVisible();

  await staff.reload();
  await expect(staff.getByText("Thanks, one question.")).toBeVisible();
  await staff.getByLabel("Response (required to decline)").fill("Agreed, we will plan it.");
  await staff.getByRole("button", { name: "Accept" }).click();
  await expect(staff.getByText("Response: Agreed, we will plan it.")).toBeVisible();
  await client.reload();
  await expect(client.getByText("Response: Agreed, we will plan it.")).toBeVisible();
  await staffCtx.close(); await clientCtx.close();
});
