import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

vi.mock("next/navigation", () => ({ useSearchParams: () => new URLSearchParams(), useRouter: () => ({ push: vi.fn() }) }));
import { InquiryForm } from "./InquiryForm";

const fetchMock = vi.fn();
beforeEach(() => { fetchMock.mockReset(); vi.stubGlobal("fetch", fetchMock); sessionStorage.clear(); });
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

// The form also reads the attachment settings when it opens; what these tests care about is whether an inquiry was SENT.
const inquiriesSent = () => fetchMock.mock.calls.filter((c) => c[0] === "/api/inquiries");

async function fillValid(user: ReturnType<typeof userEvent.setup>) {
  await user.type(screen.getByLabelText("Full name"), "Amina Otieno");
  await user.type(screen.getByLabelText("Business email"), "amina@example.com");
  await user.type(screen.getByLabelText("What do you want to achieve?"), "We need a patient portal with online booking for our clinics.");
  await user.click(screen.getByRole("checkbox"));
}

describe("the hidden anti-spam field", () => {
  it("when something fills it, nothing is sent, and the person is told rather than left with a dead button", async () => {
    const user = userEvent.setup();
    render(<InquiryForm />);
    await fillValid(user);
    await user.type(screen.getByLabelText("Website", { selector: "input" }), "http://spam.example");
    await user.click(screen.getByRole("button", { name: "Send inquiry" }));
    expect(inquiriesSent()).toHaveLength(0);
    expect((await screen.findByRole("alert")).textContent).toMatch(/refresh the page/i);
  });

  it("when it is empty (a normal visitor) the inquiry is sent", async () => {
    fetchMock.mockResolvedValue({ ok: true, status: 200, json: async () => ({ data: { reference: "PM-261028-ABCD1234" } }) });
    const user = userEvent.setup();
    render(<InquiryForm />);
    await fillValid(user);
    await user.click(screen.getByRole("button", { name: "Send inquiry" }));
    expect(await screen.findByText("PM-261028-ABCD1234")).toBeTruthy();
    expect(inquiriesSent()).toHaveLength(1);
  });
});
