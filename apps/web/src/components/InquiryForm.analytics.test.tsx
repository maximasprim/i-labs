import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

vi.mock("next/navigation", () => ({ useSearchParams: () => new URLSearchParams(), useRouter: () => ({ push: vi.fn() }) }));
const track = vi.fn();
vi.mock("@/lib/analytics", () => ({ track: (...a: unknown[]) => track(...a) }));
import { InquiryForm } from "./InquiryForm";

const fetchMock = vi.fn();
beforeEach(() => { track.mockReset(); fetchMock.mockReset(); vi.stubGlobal("fetch", fetchMock); sessionStorage.clear(); });
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

describe("inquiry form analytics", () => {
  it("reports one start and one completion, and never anything the visitor typed", async () => {
    fetchMock.mockResolvedValue({ ok: true, status: 200, json: async () => ({ data: { reference: "PM-261028-ABCD1234" } }) });
    const user = userEvent.setup();
    render(<InquiryForm />);
    await user.type(screen.getByLabelText("Full name"), "Amina Otieno");
    await user.type(screen.getByLabelText("Business email"), "amina@example.com");
    await user.type(screen.getByLabelText("What do you want to achieve?"), "We need a patient portal with online booking for our clinics.");
    await user.click(screen.getByRole("checkbox"));
    expect(track.mock.calls.filter((c) => c[0] === "project_form_start")).toHaveLength(1);
    await user.click(screen.getByRole("button", { name: "Send inquiry" }));
    await screen.findByText("PM-261028-ABCD1234");
    expect(track.mock.calls.filter((c) => c[0] === "project_form_complete")).toHaveLength(1);
    const everything = JSON.stringify(track.mock.calls);
    for (const secret of ["Amina", "example.com", "patient portal", "PM-261028"]) expect(everything, secret).not.toContain(secret);
  });
  it("does not report a completion when the send fails", async () => {
    fetchMock.mockResolvedValue({ ok: false, status: 500, json: async () => ({ error: { message: "nope" } }) });
    const user = userEvent.setup();
    render(<InquiryForm />);
    await user.type(screen.getByLabelText("Full name"), "Amina Otieno");
    await user.type(screen.getByLabelText("Business email"), "amina@example.com");
    await user.type(screen.getByLabelText("What do you want to achieve?"), "We need a patient portal with online booking for our clinics.");
    await user.click(screen.getByRole("checkbox"));
    await user.click(screen.getByRole("button", { name: "Send inquiry" }));
    await screen.findByRole("alert");
    expect(track.mock.calls.some((c) => c[0] === "project_form_complete")).toBe(false);
  });
});
