import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

const { push } = vi.hoisted(() => ({ push: vi.fn() }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push }) }));
vi.mock("@/components/ConsultLink", () => ({ ConsultLink: () => null })); // it makes its own request, which these tests do not model
vi.mock("next/dynamic", async () => {
  const { AssistantPanel } = await import("./AssistantPanel");
  return { default: () => AssistantPanel };
});

import { AssistantPanel } from "./AssistantPanel";
import { AssistantWidget } from "./AssistantWidget";
import { PREFILL_KEY } from "@/lib/assistant";
import { BRIEF_KEY } from "@/lib/briefPrefill";

const fetchMock = vi.fn();
beforeEach(() => { push.mockClear(); fetchMock.mockReset(); vi.stubGlobal("fetch", fetchMock); sessionStorage.clear(); });
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

const reply = (over: Record<string, unknown> = {}) => ({ sessionId: "abcdefghijklmnopqrstuvwxyz012345", reply: "A portal could work. Who will use it?", mode: "ai", recommendations: [{ slug: "web-development", title: "Web Design & Development", url: "/services/web-development" }], escalate: false, cta: "/start-a-project", disclosure: "AI", ...over });
const answer = (data: unknown, status = 200) => fetchMock.mockResolvedValueOnce({ ok: status < 400, status, json: async () => ({ data }) });
const bodyOf = (i: number) => JSON.parse(fetchMock.mock.calls[i][1].body);

describe("AssistantPanel", () => {
  it("is an accessible dialog with a disclosure and a labelled input", () => {
    render(<AssistantPanel onClose={() => {}} />);
    expect(screen.getByRole("dialog", { name: "PriMus Technology Assistant" })).toBeTruthy();
    expect(screen.getByText(/AI-generated answers/)).toBeTruthy();
    expect(screen.getByRole("log")).toBeTruthy();
    expect(document.activeElement).toBe(screen.getByLabelText("Your message"));
  });

  it("sends a message, shows the reply and recommendations, and keeps the session", async () => {
    answer(reply()); answer(reply({ reply: "Thanks. Any integrations?" }));
    const user = userEvent.setup();
    render(<AssistantPanel onClose={() => {}} />);
    await user.type(screen.getByLabelText("Your message"), "We need a customer portal");
    await user.click(screen.getByRole("button", { name: "Send" }));
    await screen.findByText("A portal could work. Who will use it?");
    expect(screen.getByRole("link", { name: "Web Design & Development" }).getAttribute("href")).toBe("/services/web-development");
    expect(bodyOf(0)).toEqual({ message: "We need a customer portal" });
    await user.type(screen.getByLabelText("Your message"), "20 staff");
    await user.keyboard("{Enter}");
    await screen.findByText("Thanks. Any integrations?");
    expect(bodyOf(1)).toEqual({ message: "20 staff", sessionId: "abcdefghijklmnopqrstuvwxyz012345" });
  });

  it("starter prompts send immediately", async () => {
    answer(reply());
    const user = userEvent.setup();
    render(<AssistantPanel onClose={() => {}} />);
    await user.click(screen.getByRole("button", { name: /automate parts of my business/ }));
    await screen.findByText("A portal could work. Who will use it?");
    expect(bodyOf(0).message).toMatch(/automate/);
  });

  it("shows replies as plain text, so markup in a reply cannot run", async () => {
    answer(reply({ reply: '<img src=x onerror="window.__pwned=1"> <script>window.__pwned=2</script> hello', recommendations: [] }));
    const user = userEvent.setup();
    const { container } = render(<AssistantPanel onClose={() => {}} />);
    await user.type(screen.getByLabelText("Your message"), "hi");
    await user.keyboard("{Enter}");
    await screen.findByText(/hello/);
    expect(container.querySelector("img, script")).toBeNull();
    expect((window as unknown as { __pwned?: number }).__pwned).toBeUndefined();
    expect(screen.getByText(/<img src=x/)).toBeTruthy();
  });

  it("Shift+Enter adds a line instead of sending; empty input cannot be sent", async () => {
    const user = userEvent.setup();
    render(<AssistantPanel onClose={() => {}} />);
    expect((screen.getByRole("button", { name: "Send" }) as HTMLButtonElement).disabled).toBe(true);
    await user.type(screen.getByLabelText("Your message"), "line one{Shift>}{Enter}{/Shift}line two");
    expect((screen.getByLabelText("Your message") as HTMLTextAreaElement).value).toBe("line one\nline two");
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("limits message length in the input", () => {
    render(<AssistantPanel onClose={() => {}} />);
    expect(screen.getByLabelText("Your message").getAttribute("maxlength")).toBe("1000");
  });

  it("offers the project form after two turns, and carries only the visitor's words", async () => {
    answer(reply({ reply: "We are certified experts. Who will use it?", recommendations: [] })); answer(reply({ reply: "Noted.", recommendations: [] }));
    const user = userEvent.setup();
    render(<AssistantPanel onClose={() => {}} />);
    expect(screen.queryByRole("link", { name: "Continue to the project form" })).toBeNull();
    await user.type(screen.getByLabelText("Your message"), "I need a CRM"); await user.keyboard("{Enter}");
    await screen.findByText(/certified experts/);
    await user.type(screen.getByLabelText("Your message"), "For 20 staff"); await user.keyboard("{Enter}");
    const link = await screen.findByRole("link", { name: "Continue to the project form" });
    expect(link.getAttribute("href")).toBe("/start-a-project");
    await user.click(link);
    expect(sessionStorage.getItem(PREFILL_KEY)).toBe("I need a CRM\n\nFor 20 staff");
    expect(screen.getByText(/nothing is sent until you submit a form/i)).toBeTruthy();
  });

  it("offers the form straight away when the assistant hands over to the team", async () => {
    answer(reply({ reply: "The team confirms pricing.", escalate: true, recommendations: [] }));
    const user = userEvent.setup();
    render(<AssistantPanel onClose={() => {}} />);
    await user.type(screen.getByLabelText("Your message"), "How much?"); await user.keyboard("{Enter}");
    expect(await screen.findByRole("link", { name: "Continue to the project form" })).toBeTruthy();
  });

  it.each([[429, /sending messages quickly/], [503, /not available right now/], [500, /could not reach/]])("shows a helpful error for HTTP %i and keeps the text", async (status, text) => {
    fetchMock.mockResolvedValueOnce({ ok: false, status, json: async () => ({}) });
    const user = userEvent.setup();
    render(<AssistantPanel onClose={() => {}} />);
    await user.type(screen.getByLabelText("Your message"), "keep this text"); await user.keyboard("{Enter}");
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(text));
    expect((screen.getByLabelText("Your message") as HTMLTextAreaElement).value).toBe("keep this text");
  });

  it("Escape closes the panel", async () => {
    const onClose = vi.fn();
    const user = userEvent.setup();
    render(<AssistantPanel onClose={onClose} />);
    await user.keyboard("{Escape}");
    expect(onClose).toHaveBeenCalled();
  });
});

describe("AssistantWidget", () => {
  const enable = (on: boolean) => fetchMock.mockResolvedValueOnce({ ok: true, status: 200, json: async () => ({ data: { enabled: on } }) });

  it("renders nothing when the assistant is switched off or the status cannot be read", async () => {
    enable(false);
    const { container, unmount } = render(<AssistantWidget />);
    await waitFor(() => expect(fetchMock).toHaveBeenCalledWith("/api/assistant/status"));
    expect(container.firstChild).toBeNull();
    unmount();
    fetchMock.mockRejectedValueOnce(new Error("offline"));
    const second = render(<AssistantWidget />);
    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2));
    expect(second.container.firstChild).toBeNull();
  });

  it("opens on demand, moves focus into the chat, and returns focus to the launcher on close", async () => {
    const user = userEvent.setup();
    enable(true);
    render(<AssistantWidget />);
    const launcher = await screen.findByRole("button", { name: "Ask our assistant" });
    expect(launcher.getAttribute("aria-expanded")).toBe("false");
    expect(screen.queryByRole("dialog")).toBeNull();
    await user.click(launcher);
    expect(screen.getByRole("dialog")).toBeTruthy();
    expect(document.activeElement).toBe(screen.getByLabelText("Your message"));
    expect(launcher.getAttribute("aria-expanded")).toBe("true");
    expect(screen.getAllByRole("button", { name: "Close assistant" })).toHaveLength(2); // header button and the launcher
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(document.activeElement).toBe(screen.getByRole("button", { name: "Ask our assistant" }));
  });
});

describe("Create a project brief from the chat", () => {
  const brief = { category: "ai", features: ["Chat assistant"], platforms: ["Web"], integrations: [], objectives: "Answer customer questions.", audience: "Support agents", timeline: "", budgetRange: "", extra: "" };

  async function twoTurns(user: ReturnType<typeof userEvent.setup>) {
    answer(reply({ recommendations: [] })); answer(reply({ recommendations: [] }));
    await user.type(screen.getByLabelText("Your message"), "I need an AI assistant"); await user.keyboard("{Enter}");
    await screen.findAllByText(/A portal could work/);
    await user.type(screen.getByLabelText("Your message"), "For support agents"); await user.keyboard("{Enter}");
    return screen.findByRole("button", { name: "Create a project brief from this chat" });
  }

  it("is offered only after the conversation has started", async () => {
    render(<AssistantPanel onClose={() => {}} />);
    expect(screen.queryByRole("button", { name: /Create a project brief/ })).toBeNull();
  });

  it("requests the brief for this session, stores it, and opens the builder", async () => {
    const user = userEvent.setup();
    render(<AssistantPanel onClose={() => {}} />);
    const btn = await twoTurns(user);
    fetchMock.mockResolvedValueOnce({ ok: true, status: 200, json: async () => ({ data: { brief, mode: "ai" } }) });
    await user.click(btn);
    await waitFor(() => expect(push).toHaveBeenCalledWith("/project-builder"));
    const [url, init] = fetchMock.mock.calls[2];
    expect(url).toBe("/api/assistant/brief");
    expect(JSON.parse(init.body)).toEqual({ sessionId: "abcdefghijklmnopqrstuvwxyz012345" });
    expect(JSON.parse(sessionStorage.getItem(BRIEF_KEY)!).category).toBe("ai");
  });

  it.each([[404, /conversation has ended/], [422, /Tell me about your project/], [429, /sending messages quickly/], [503, /could not prepare the brief/]])("explains HTTP %i and does not navigate", async (status, text) => {
    const user = userEvent.setup();
    render(<AssistantPanel onClose={() => {}} />);
    const btn = await twoTurns(user);
    fetchMock.mockResolvedValueOnce({ ok: false, status, json: async () => ({}) });
    await user.click(btn);
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(text));
    expect(push).not.toHaveBeenCalled();
    expect(sessionStorage.getItem(BRIEF_KEY)).toBeNull();
  });
});
