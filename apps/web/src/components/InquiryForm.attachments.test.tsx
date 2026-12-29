import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

vi.mock("next/navigation", () => ({ useSearchParams: () => new URLSearchParams(), useRouter: () => ({ push: vi.fn() }) }));
import { InquiryForm } from "./InquiryForm";

const config = { data: { enabled: true, maxBytes: 4194304, maxFiles: 3, accept: [".pdf"], pendingHours: 24 } };
const reply = (status: number, body: unknown) => ({ ok: status < 400, status, json: async () => body });
const ID = "00000000-0000-4000-8000-000000000001";

let inquiry: ReturnType<typeof vi.fn>, upload: ReturnType<typeof vi.fn>, cfg: unknown;
beforeEach(() => {
  cfg = config; sessionStorage.clear();
  inquiry = vi.fn(async () => reply(201, { data: { reference: "PM-1" } }));
  upload = vi.fn(async () => reply(201, { data: { id: ID, name: "brief.pdf", kind: "pdf", size: 20 } }));
  vi.stubGlobal("fetch", vi.fn(async (url: string, init: { body: unknown }) => (url === "/api/uploads/config" ? reply(200, cfg) : url === "/api/uploads" ? upload(url, init) : inquiry(url, init))));
});
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

const user = () => userEvent.setup({ applyAccept: false });
async function fillValid(u: ReturnType<typeof userEvent.setup>) {
  await u.type(screen.getByLabelText("Full name"), "Amina Otieno");
  await u.type(screen.getByLabelText("Business email"), "amina@example.com");
  await u.type(screen.getByLabelText("What do you want to achieve?"), "We need a patient portal with online booking for our clinics.");
  await u.click(screen.getByRole("checkbox"));
}
const sentBody = () => JSON.parse(inquiry.mock.calls[0][1].body as string);
const pdf = () => new File([new Uint8Array(20)], "brief.pdf", { type: "application/pdf" });

describe("the inquiry form with attachments", () => {
  it("sends the ids of the files that were attached", async () => {
    render(<InquiryForm />);
    const u = user();
    await u.upload(await screen.findByLabelText("Attachments (optional)"), pdf());
    await screen.findByText("Attached");
    await fillValid(u);
    await u.click(screen.getByRole("button", { name: "Send inquiry" }));
    expect(await screen.findByText("PM-1")).toBeTruthy();
    expect(sentBody().attachmentIds).toEqual([ID]);
  });

  it("does not include a file that was removed", async () => {
    render(<InquiryForm />);
    const u = user();
    await u.upload(await screen.findByLabelText("Attachments (optional)"), pdf());
    await screen.findByText("Attached");
    await u.click(screen.getByRole("button", { name: "Remove brief.pdf" }));
    await fillValid(u);
    await u.click(screen.getByRole("button", { name: "Send inquiry" }));
    await screen.findByText("PM-1");
    expect(sentBody().attachmentIds).toEqual([]);
  });

  it("waits for a file that is still uploading instead of sending without it", async () => {
    let finish!: (v: unknown) => void;
    upload.mockImplementation(() => new Promise((r) => { finish = r; }));
    render(<InquiryForm />);
    const u = user();
    await u.upload(await screen.findByLabelText("Attachments (optional)"), pdf());
    await fillValid(u);
    await u.click(screen.getByRole("button", { name: "Send inquiry" }));
    expect((await screen.findByText(/still being attached/i)).getAttribute("role")).toBe("alert");
    expect(inquiry).not.toHaveBeenCalled();
    finish(reply(201, { data: { id: ID } }));
    await screen.findByText("Attached");
    await u.click(screen.getByRole("button", { name: "Send inquiry" }));
    await screen.findByText("PM-1");
    expect(sentBody().attachmentIds).toEqual([ID]);
  });

  it("shows the server's complaint about an attachment next to the picker, and keeps what was typed", async () => {
    inquiry.mockResolvedValue(reply(422, { error: { code: "validation_failed", message: "Some fields need attention.", fields: { attachmentIds: "One of your attachments expired or could not be used. Please attach it again." } } }));
    render(<InquiryForm />);
    const u = user();
    await u.upload(await screen.findByLabelText("Attachments (optional)"), pdf());
    await screen.findByText("Attached");
    await fillValid(u);
    await u.click(screen.getByRole("button", { name: "Send inquiry" }));
    expect(await screen.findByText(/attach it again/i)).toBeTruthy();
    expect((screen.getByLabelText("Full name") as HTMLInputElement).value).toBe("Amina Otieno");
    expect(screen.queryByText("PM-1")).toBeNull();
  });

  it("has no picker and sends an empty list when attachments are off", async () => {
    cfg = { data: { enabled: false } };
    render(<InquiryForm />);
    const u = user();
    await new Promise((r) => setTimeout(r, 30));
    expect(screen.queryByLabelText("Attachments (optional)")).toBeNull();
    await fillValid(u);
    await u.click(screen.getByRole("button", { name: "Send inquiry" }));
    await waitFor(() => expect(inquiry).toHaveBeenCalled());
    expect(sentBody().attachmentIds).toEqual([]);
  });
});
