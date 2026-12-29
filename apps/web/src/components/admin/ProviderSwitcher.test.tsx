import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

const { refresh } = vi.hoisted(() => ({ refresh: vi.fn() }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh, push: vi.fn() }) }));
import { ProviderSwitcher, type AssistantStatus } from "./ProviderSwitcher";

const status: AssistantStatus = {
  providers: [
    { name: "gemini", model: "gemini-3.6-flash", state: "ready", primary: true, fallback: false },
    { name: "openai", model: "gpt-5.6", state: "ready", primary: false, fallback: true },
    { name: "anthropic", model: null, state: "not_configured", primary: false, fallback: false },
  ],
  chain: ["gemini", "openai"], requestsToday: 3, dailyLimit: 2000, sessions: 1,
};
const fetchMock = vi.fn();
beforeEach(() => { fetchMock.mockReset(); refresh.mockClear(); vi.stubGlobal("fetch", fetchMock); });
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

describe("ProviderSwitcher", () => {
  it("shows every provider with its state and only offers valid switches", () => {
    render(<ProviderSwitcher status={status} />);
    const rows = screen.getAllByRole("row").slice(1);
    expect(rows).toHaveLength(3);
    expect(within(rows[0]).getByText("Active")).toBeTruthy();
    expect(within(rows[0]).queryByRole("button")).toBeNull();
    expect(within(rows[1]).getByRole("button", { name: "Make OpenAI the active provider" })).toBeTruthy();
    expect(within(rows[2]).getByText("No API key")).toBeTruthy();
    expect(within(rows[2]).queryByRole("button")).toBeNull();
  });
  it("switches with the CSRF header and refreshes", async () => {
    fetchMock.mockResolvedValue({ ok: true, status: 200, json: async () => ({}) });
    const user = userEvent.setup();
    render(<ProviderSwitcher status={status} />);
    await user.click(screen.getByRole("button", { name: "Make OpenAI the active provider" }));
    await waitFor(() => expect(refresh).toHaveBeenCalled());
    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe("/api/admin/assistant/provider");
    expect(init.headers["X-Requested-With"]).toBe("pm-admin");
    expect(JSON.parse(init.body)).toEqual({ provider: "openai" });
    expect(screen.getByRole("status").textContent).toMatch(/OpenAI is now the active provider/);
  });
  it("shows the server's reason when a switch is refused", async () => {
    fetchMock.mockResolvedValue({ ok: false, status: 409, json: async () => ({ error: { message: "That provider has no API key on the AI service." } }) });
    const user = userEvent.setup();
    render(<ProviderSwitcher status={status} />);
    await user.click(screen.getByRole("button", { name: "Make OpenAI the active provider" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/no API key/));
    expect(refresh).not.toHaveBeenCalled();
  });
});
