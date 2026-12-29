import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { InquiryForm } from "./InquiryForm";
import { PREFILL_KEY } from "@/lib/assistant";

beforeEach(() => sessionStorage.clear());
afterEach(cleanup);

describe("InquiryForm prefill from the assistant", () => {
  it("fills the description, says where it came from, and clears the stored text", async () => {
    sessionStorage.setItem(PREFILL_KEY, "I need a CRM\n\nFor 20 staff");
    render(<InquiryForm />);
    await waitFor(() => expect((screen.getByLabelText("What do you want to achieve?") as HTMLTextAreaElement).value).toBe("I need a CRM\n\nFor 20 staff"));
    expect(screen.getByRole("note").textContent).toMatch(/Filled in from your chat/);
    expect(sessionStorage.getItem(PREFILL_KEY)).toBeNull();
  });
  it("stays empty without a chat, and nothing is submitted automatically", () => {
    const fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);
    render(<InquiryForm />);
    expect((screen.getByLabelText("What do you want to achieve?") as HTMLTextAreaElement).value).toBe("");
    expect(screen.queryByRole("note")).toBeNull();
    expect(fetchMock.mock.calls.filter((c) => c[0] === "/api/inquiries")).toHaveLength(0);
    vi.unstubAllGlobals();
  });
});
