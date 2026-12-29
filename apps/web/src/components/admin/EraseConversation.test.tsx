import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

const { push, refresh } = vi.hoisted(() => ({ push: vi.fn(), refresh: vi.fn() }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push, refresh }) }));
import { EraseConversation } from "./EraseConversation";

const ID = "11111111-2222-3333-4444-555555555555";
const fetchMock = vi.fn();
beforeEach(() => { fetchMock.mockReset(); push.mockClear(); refresh.mockClear(); vi.stubGlobal("fetch", fetchMock); });
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

describe("EraseConversation", () => {
  it("does nothing until the person confirms, and can be backed out of", async () => {
    const user = userEvent.setup();
    render(<EraseConversation id={ID} />);
    await user.click(screen.getByRole("button", { name: "Erase this conversation" }));
    expect(fetchMock).not.toHaveBeenCalled();
    expect(screen.getByText(/permanently deletes/)).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "Keep it" }));
    expect(fetchMock).not.toHaveBeenCalled();
    expect(screen.getByRole("button", { name: "Erase this conversation" })).toBeTruthy();
  });
  it("sends the CSRF header to the right place, then returns to the list", async () => {
    fetchMock.mockResolvedValue({ ok: true, status: 200, json: async () => ({ data: { erased: true } }) });
    const user = userEvent.setup();
    render(<EraseConversation id={ID} />);
    await user.click(screen.getByRole("button", { name: "Erase this conversation" }));
    await user.click(screen.getByRole("button", { name: "Yes, erase it" }));
    await waitFor(() => expect(push).toHaveBeenCalledWith("/admin/conversations"));
    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe(`/api/admin/conversations/${ID}/erase`);
    expect(init.method).toBe("POST");
    expect(init.headers["X-Requested-With"]).toBe("pm-admin");
  });
  it("explains a refusal instead of pretending it worked", async () => {
    fetchMock.mockResolvedValue({ ok: false, status: 403, json: async () => ({ error: { message: "Forbidden" } }) });
    const user = userEvent.setup();
    render(<EraseConversation id={ID} />);
    await user.click(screen.getByRole("button", { name: "Erase this conversation" }));
    await user.click(screen.getByRole("button", { name: "Yes, erase it" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/Only owners and admins/);
    expect(push).not.toHaveBeenCalled();
  });
  it("reports a network failure and a missing conversation", async () => {
    const user = userEvent.setup();
    fetchMock.mockRejectedValueOnce(new Error("offline"));
    render(<EraseConversation id={ID} />);
    await user.click(screen.getByRole("button", { name: "Erase this conversation" }));
    await user.click(screen.getByRole("button", { name: "Yes, erase it" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/Could not reach the server/);
    fetchMock.mockResolvedValueOnce({ ok: false, status: 404, json: async () => ({ error: { message: "Not found." } }) });
    await user.click(screen.getByRole("button", { name: "Yes, erase it" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/Not found/));
    expect(push).not.toHaveBeenCalled();
  });
});
