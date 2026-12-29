import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";

vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn() }) }));
vi.mock("@/components/ConsultLink", () => ({ ConsultLink: () => null }));
vi.mock("next/dynamic", async () => {
  const { AssistantPanel } = await import("./AssistantPanel");
  return { default: () => AssistantPanel };
});

import { AssistantPanel } from "./AssistantPanel";
import { AssistantWidget } from "./AssistantWidget";
import userEvent from "@testing-library/user-event";

const fetchMock = vi.fn();
beforeEach(() => { fetchMock.mockReset(); vi.stubGlobal("fetch", fetchMock); sessionStorage.clear(); });
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

describe("chat window tells visitors when chats are saved", () => {
  it("says nothing when chats are not saved", () => {
    render(<AssistantPanel onClose={() => {}} />);
    expect(screen.queryByTestId("retention-notice")).toBeNull();
    cleanup();
    render(<AssistantPanel onClose={() => {}} retentionDays={0} />);
    expect(screen.queryByTestId("retention-notice")).toBeNull();
  });
  it("states how long, in plain words, when they are saved", () => {
    render(<AssistantPanel onClose={() => {}} retentionDays={30} />);
    expect(screen.getByTestId("retention-notice").textContent).toMatch(/saved for 30 days so our team can review it/);
    cleanup();
    render(<AssistantPanel onClose={() => {}} retentionDays={1} />);
    expect(screen.getByTestId("retention-notice").textContent).toMatch(/1 day\b/);
  });
  it("the widget passes the number from the status endpoint to the window", async () => {
    fetchMock.mockResolvedValue({ ok: true, status: 200, json: async () => ({ data: { enabled: true, retentionDays: 14 } }) });
    const user = userEvent.setup();
    render(<AssistantWidget />);
    await user.click(await screen.findByRole("button", { name: "Ask our assistant" }));
    expect((await screen.findByTestId("retention-notice")).textContent).toMatch(/14 days/);
  });
  it.each([[0], [-5], [2.5], ["30"], [null], [undefined]])("ignores a nonsensical value (%s) and shows no notice", async (v) => {
    fetchMock.mockResolvedValue({ ok: true, status: 200, json: async () => ({ data: { enabled: true, retentionDays: v } }) });
    const user = userEvent.setup();
    render(<AssistantWidget />);
    await user.click(await screen.findByRole("button", { name: "Ask our assistant" }));
    await waitFor(() => expect(screen.getByRole("dialog")).toBeTruthy());
    expect(screen.queryByTestId("retention-notice")).toBeNull();
  });
  it("still works with the older status shape that has no retention field", async () => {
    fetchMock.mockResolvedValue({ ok: true, status: 200, json: async () => ({ data: { enabled: true } }) });
    render(<AssistantWidget />);
    expect(await screen.findByRole("button", { name: "Ask our assistant" })).toBeTruthy();
  });
});
