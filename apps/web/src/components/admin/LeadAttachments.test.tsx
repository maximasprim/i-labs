import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

const refresh = vi.fn();
vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh, push: vi.fn() }) }));
import { LeadAttachments } from "./LeadAttachments";

const files = [
  { id: "11111111-1111-4111-8111-111111111111", name: "brief.pdf", kind: "pdf", size: 120000, createdAt: "2026-11-01T09:00:00Z" },
  { id: "22222222-2222-4222-8222-222222222222", name: "<img src=x onerror=alert(1)>.png", kind: "png", size: 2048, createdAt: "2026-11-01T09:01:00Z" },
];
const fetchMock = vi.fn();
beforeEach(() => { refresh.mockClear(); fetchMock.mockReset().mockResolvedValue({ ok: true, status: 200, json: async () => ({ data: { erased: true } }) }); vi.stubGlobal("fetch", fetchMock); });
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

describe("attached files on a lead", () => {
  it("says so when there are none", () => {
    render(<LeadAttachments attachments={[]} role="owner" />);
    expect(screen.getByText("No files attached.")).toBeTruthy();
  });

  it("lists each file with a download link, showing names as plain text", () => {
    render(<LeadAttachments attachments={files} role="sales" />);
    expect(screen.getByRole("link", { name: "Download brief.pdf" }).getAttribute("href")).toBe("/api/admin/uploads/11111111-1111-4111-8111-111111111111/download");
    expect(screen.getByText(files[1].name)).toBeTruthy();
    expect(document.querySelector("img")).toBeNull();
    expect(screen.getByText(/PDF · 117 KB/)).toBeTruthy();
    expect(screen.getByText(/PNG image · 2 KB/)).toBeTruthy();
  });

  it.each(["sales", "editor", "client", ""])("hides the erase button from %s", (role) => {
    render(<LeadAttachments attachments={files} role={role} />);
    expect(screen.queryByRole("button", { name: /^Erase/ })).toBeNull();
    expect(screen.getAllByRole("link")).toHaveLength(2);
  });

  it.each(["owner", "admin"])("lets %s erase a file, after asking, and refreshes the page", async (role) => {
    const u = userEvent.setup();
    render(<LeadAttachments attachments={files} role={role} />);
    await u.click(screen.getByRole("button", { name: "Erase brief.pdf" }));
    expect(fetchMock).not.toHaveBeenCalled(); // asking first
    expect(screen.getByRole("group", { name: "Confirm erasing brief.pdf" })).toBeTruthy();
    await u.click(screen.getByRole("button", { name: "Yes, erase it" }));
    await waitFor(() => expect(refresh).toHaveBeenCalled());
    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe("/api/admin/uploads/11111111-1111-4111-8111-111111111111/erase");
    expect(init.method).toBe("POST");
    expect(init.headers["X-Requested-With"]).toBe("pm-admin");
  });

  it("does nothing when the person chooses to keep the file", async () => {
    const u = userEvent.setup();
    render(<LeadAttachments attachments={files} role="owner" />);
    await u.click(screen.getByRole("button", { name: "Erase brief.pdf" }));
    await u.click(screen.getByRole("button", { name: "Keep it" }));
    expect(fetchMock).not.toHaveBeenCalled();
    expect(screen.queryByRole("group")).toBeNull();
    expect(screen.getByRole("button", { name: "Erase brief.pdf" })).toBeTruthy();
  });

  it("says plainly when the server refuses or cannot be reached, and does not refresh", async () => {
    const u = userEvent.setup();
    render(<LeadAttachments attachments={files} role="admin" />);
    fetchMock.mockResolvedValueOnce({ ok: false, status: 403, json: async () => ({}) });
    await u.click(screen.getByRole("button", { name: "Erase brief.pdf" }));
    await u.click(screen.getByRole("button", { name: "Yes, erase it" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/only owners and admins/i);
    fetchMock.mockRejectedValueOnce(new Error("offline"));
    await u.click(screen.getByRole("button", { name: "Yes, erase it" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/could not reach/i));
    expect(refresh).not.toHaveBeenCalled();
  });
});
