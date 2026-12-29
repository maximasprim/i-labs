import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn() }) }));
vi.mock("@/components/ConsultLink", () => ({ ConsultLink: () => null }));
import { AssistantPanel } from "./AssistantPanel";

const fetchMock = vi.fn();
beforeEach(() => {
  fetchMock.mockReset(); vi.stubGlobal("fetch", fetchMock); sessionStorage.clear();
  fetchMock.mockResolvedValue({ ok: true, status: 200, json: async () => ({ data: { sessionId: "abcdefghijklmnopqrstuvwxyz012345", reply: "Hello there.", mode: "ai", escalate: false, cta: "/start-a-project", recommendations: [] } }) });
});
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

describe("keyboard focus in the chat window", () => {
  it("returns to the message box after a reply, so the person can keep typing and Escape still works", async () => {
    const onClose = vi.fn();
    const user = userEvent.setup();
    render(<AssistantPanel onClose={onClose} />);
    const box = screen.getByLabelText("Your message");
    await user.type(box, "hello");
    await user.click(screen.getByRole("button", { name: "Send" }));
    await screen.findByText("Hello there.");
    await waitFor(() => expect(document.activeElement).toBe(box));
    await user.keyboard("{Escape}");
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("Escape closes the chat even when focus has been lost to the bare page", async () => {
    const onClose = vi.fn();
    const user = userEvent.setup();
    render(<AssistantPanel onClose={onClose} />);
    (document.activeElement as HTMLElement).blur();
    expect(document.activeElement).toBe(document.body);
    await user.keyboard("{Escape}");
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("Escape pressed in another field on the page does not close the chat", async () => {
    const onClose = vi.fn();
    const user = userEvent.setup();
    render(<><input aria-label="Page search" /><AssistantPanel onClose={onClose} /></>);
    const other = screen.getByLabelText("Page search");
    await user.click(other);
    await user.type(other, "abc");
    await user.keyboard("{Escape}");
    expect(onClose).not.toHaveBeenCalled();
    expect(document.activeElement).toBe(other);
  });

  it("does not pull focus back if the person moved to another field while the reply was loading", async () => {
    let release!: () => void;
    fetchMock.mockReset();
    fetchMock.mockReturnValue(new Promise((res) => { release = () => res({ ok: true, status: 200, json: async () => ({ data: { sessionId: "abcdefghijklmnopqrstuvwxyz012345", reply: "Hello there.", mode: "ai", escalate: false, cta: "/start-a-project", recommendations: [] } }) }); }));
    const user = userEvent.setup();
    render(<><input aria-label="Page search" /><AssistantPanel onClose={vi.fn()} /></>);
    await user.type(screen.getByLabelText("Your message"), "hi");
    await user.click(screen.getByRole("button", { name: "Send" }));
    const other = screen.getByLabelText("Page search");
    await user.click(other);
    release();
    await screen.findByText("Hello there.");
    expect(document.activeElement).toBe(other);
  });
});
