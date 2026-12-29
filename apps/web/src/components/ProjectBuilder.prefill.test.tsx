import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ProjectBuilder } from "./ProjectBuilder";
import { BRIEF_KEY } from "@/lib/briefPrefill";

const brief = { category: "ai", features: ["Chat assistant", "Search over your documents"], platforms: ["Web"], integrations: ["WhatsApp Business"], objectives: "Answer customer questions from our policy documents.", audience: "Support agents", timeline: "1 to 3 months", budgetRange: "", extra: "Must support Swahili." };
const fetchMock = vi.fn();
beforeEach(() => { sessionStorage.clear(); fetchMock.mockReset(); vi.stubGlobal("fetch", fetchMock); });
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

async function next(user: ReturnType<typeof userEvent.setup>, times: number) {
  for (let i = 0; i < times; i++) await user.click(screen.getByRole("button", { name: "Continue" }));
}

describe("ProjectBuilder with a brief from the assistant", () => {
  it("shows a clear notice and carries the values into every step for review", async () => {
    sessionStorage.setItem(BRIEF_KEY, JSON.stringify(brief));
    const user = userEvent.setup();
    render(<ProjectBuilder />);
    await screen.findByText(/prepared from your chat by our AI assistant/);
    expect(screen.getByRole("radio", { name: /AI-powered solution/ }).getAttribute("aria-checked")).toBe("true");
    await next(user, 1);
    expect((screen.getByLabelText("Chat assistant") as HTMLInputElement).checked).toBe(true);
    expect((screen.getByLabelText("Web") as HTMLInputElement).checked).toBe(true);
    await next(user, 1);
    expect((screen.getByLabelText(/What do you want to achieve/) as HTMLTextAreaElement).value).toBe(brief.objectives);
    expect((screen.getByLabelText(/Who will use it/) as HTMLInputElement).value).toBe("Support agents");
    await next(user, 1);
    expect((screen.getByLabelText("WhatsApp Business") as HTMLInputElement).checked).toBe(true);
    await next(user, 1);
    expect((screen.getByLabelText("Preferred timeline") as HTMLSelectElement).value).toBe("1 to 3 months");
    expect((screen.getByLabelText(/Anything else/) as HTMLTextAreaElement).value).toBe("Must support Swahili.");
    expect(sessionStorage.getItem(BRIEF_KEY)).toBeNull();
  });

  it("marks the submission as coming from the assistant, only after the visitor submits", async () => {
    sessionStorage.setItem(BRIEF_KEY, JSON.stringify(brief));
    fetchMock.mockResolvedValue({ ok: true, status: 201, json: async () => ({ data: { reference: "PM-1" } }) });
    const user = userEvent.setup();
    render(<ProjectBuilder />);
    await screen.findByText(/prepared from your chat/);
    expect(fetchMock).not.toHaveBeenCalled();
    await next(user, 5);
    await user.type(screen.getByLabelText("Full name"), "Amina Otieno");
    await user.type(screen.getByLabelText("Business email"), "amina@example.com");
    await user.click(screen.getByRole("checkbox", { name: /I agree/ }));
    await user.click(screen.getByRole("button", { name: "Submit brief" }));
    await waitFor(() => expect(screen.getByText("PM-1")).toBeTruthy());
    const sent = JSON.parse(fetchMock.mock.calls[0][1].body);
    expect(sent).toMatchObject({ category: "ai", fromAssistant: true, objectives: brief.objectives });
  });

  it("is untouched without a brief: no notice, no flag", async () => {
    render(<ProjectBuilder />);
    expect(screen.queryByText(/prepared from your chat/)).toBeNull();
    expect(screen.getByRole("radio", { name: /AI-powered solution/ }).getAttribute("aria-checked")).toBe("false");
  });

  it("ignores a tampered brief", async () => {
    sessionStorage.setItem(BRIEF_KEY, JSON.stringify({ ...brief, isAdmin: true }));
    render(<ProjectBuilder />);
    expect(screen.queryByText(/prepared from your chat/)).toBeNull();
  });
});
