import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

const { refresh } = vi.hoisted(() => ({ refresh: vi.fn() }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh, push: vi.fn() }) }));

import { PriorityPanel, type Scoring } from "./PriorityPanel";
import { InsightsPanel } from "./InsightsPanel";
import { ScoringForm, type ScoringConfig } from "./ScoringForm";

const fetchMock = vi.fn();
beforeEach(() => { fetchMock.mockReset(); refresh.mockClear(); vi.stubGlobal("fetch", fetchMock); });
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });
const reply = (status: number, body: unknown) => fetchMock.mockResolvedValue({ ok: status < 400, status, json: async () => body });

const scoring: Scoring = {
  score: 50, band: "medium", effective: "medium", complexity: "large", scoredAt: null, override: null,
  factors: [{ key: "consultation", label: "Consultation requested", points: 20, max: 20, reason: "Asked for a consultation" }, { key: "budget", label: "Budget preference", points: 0, max: 20, reason: "No budget preference given" }],
};

describe("PriorityPanel", () => {
  it("explains the score in plain language and says what it is based on", () => {
    render(<PriorityPanel leadId="L1" scoring={scoring} />);
    expect(screen.getByText("Score 50 out of 100")).toBeTruthy();
    expect(screen.getByText("Project size: large")).toBeTruthy();
    expect(screen.getByText("Asked for a consultation")).toBeTruthy();
    expect(screen.getByText("20 / 20")).toBeTruthy();
    expect(screen.getByText(/never on who the person is/)).toBeTruthy();
  });
  it("shows an unscored lead honestly", () => {
    render(<PriorityPanel leadId="L1" scoring={{ ...scoring, score: null, band: "", effective: "", factors: [] }} />);
    expect(screen.getByText("Not scored yet")).toBeTruthy();
  });
  it("requires a reason, then sends the override with the CSRF header", async () => {
    reply(200, {});
    const user = userEvent.setup();
    render(<PriorityPanel leadId="L1" scoring={scoring} />);
    const apply = screen.getByRole("button", { name: "Apply override" }) as HTMLButtonElement;
    expect(apply.disabled).toBe(true);
    await user.selectOptions(screen.getByRole("combobox", { name: "Priority" }), "high");
    await user.type(screen.getByLabelText(/Why\?/), "Referred by an existing client");
    expect(apply.disabled).toBe(false);
    await user.click(apply);
    await waitFor(() => expect(refresh).toHaveBeenCalled());
    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe("/api/admin/leads/L1/priority");
    expect(init.method).toBe("PUT");
    expect(init.headers["X-Requested-With"]).toBe("pm-admin");
    expect(JSON.parse(init.body)).toEqual({ band: "high", reason: "Referred by an existing client" });
  });
  it("shows an existing override with who set it and why, and can remove it", async () => {
    reply(200, {});
    const user = userEvent.setup();
    const withOverride = { ...scoring, effective: "high", override: { band: "high", reason: "Existing client referral", by: "Amina", at: "2026-10-12T09:00:00Z" } };
    render(<PriorityPanel leadId="L1" scoring={withOverride} />);
    expect(screen.getByRole("note").textContent).toMatch(/Set to high by Amina.*Existing client referral.*calculated priority is medium/);
    await user.click(screen.getByRole("button", { name: "Remove override" }));
    await waitFor(() => expect(refresh).toHaveBeenCalled());
    expect(JSON.parse(fetchMock.mock.calls[0][1].body)).toEqual({ band: null });
  });
  it("shows the server's reason when the change is refused", async () => {
    reply(422, { error: { message: "Some fields need attention.", fields: { reason: "Say why you are changing the priority (3 to 500 characters)." } } });
    const user = userEvent.setup();
    render(<PriorityPanel leadId="L1" scoring={scoring} />);
    await user.type(screen.getByLabelText(/Why\?/), "abc");
    await user.click(screen.getByRole("button", { name: "Apply override" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/Say why/));
    expect(refresh).not.toHaveBeenCalled();
  });
});

describe("InsightsPanel", () => {
  const insights = { summary: "The visitor wants a portal.", services: [{ slug: "web-development", title: "Web Design & Development", reason: "A portal." }], missing: ["Which systems they use"], followUp: "Hello [Name],\n\nThanks.\n\n[Your name]", mode: "ai", disclosure: "AI-generated draft for staff. Check it against the original request before using any of it." };

  it("says what is and is not sent before anything happens, and calls nothing automatically", () => {
    render(<InsightsPanel leadId="L1" />);
    expect(screen.getByText(/name, email and organization are never sent/)).toBeTruthy();
    expect(fetchMock).not.toHaveBeenCalled();
  });
  it("shows the summary, services, questions and an editable draft with a clear warning", async () => {
    reply(200, { data: insights });
    const user = userEvent.setup();
    render(<InsightsPanel leadId="L1" />);
    await user.click(screen.getByRole("button", { name: "Prepare summary and draft follow-up" }));
    await screen.findByText("The visitor wants a portal.");
    expect(fetchMock.mock.calls[0][0]).toBe("/api/admin/leads/L1/insights");
    expect(fetchMock.mock.calls[0][1].headers["X-Requested-With"]).toBe("pm-admin");
    expect(screen.getByRole("link", { name: "Web Design & Development" }).getAttribute("href")).toBe("/services/web-development");
    expect(screen.getByText("Which systems they use")).toBeTruthy();
    expect(screen.getByRole("note").textContent).toMatch(/AI-generated draft for staff.*Nothing here is sent automatically/);
    const draft = screen.getByLabelText(/Follow-up draft/) as HTMLTextAreaElement;
    expect(draft.value).toContain("[Name]");
    await user.type(draft, " Edited.");
    expect(draft.value).toMatch(/Edited\.$/);
  });
  it("labels a template honestly when the AI was unavailable", async () => {
    reply(200, { data: { ...insights, mode: "fallback" } });
    const user = userEvent.setup();
    render(<InsightsPanel leadId="L1" />);
    await user.click(screen.getByRole("button", { name: "Prepare summary and draft follow-up" }));
    await screen.findByText("The visitor wants a portal.");
    expect(screen.getByRole("note").textContent).toMatch(/AI was not available, so this is a simple template/);
  });
  it("copies the edited draft and reminds staff to fill in the placeholders", async () => {
    reply(200, { data: insights });
    const user = userEvent.setup(); // installs its own clipboard, so spy on it afterwards
    const writeText = vi.spyOn(navigator.clipboard, "writeText").mockResolvedValue(undefined);
    render(<InsightsPanel leadId="L1" />);
    await user.click(screen.getByRole("button", { name: "Prepare summary and draft follow-up" }));
    await user.click(await screen.findByRole("button", { name: "Copy draft" }));
    expect(writeText).toHaveBeenCalledWith(insights.followUp);
    expect((await screen.findByRole("status")).textContent).toMatch(/Replace \[Name\] and \[Your name\]/);
  });
  it.each([[503, /not connected/], [502, /could not prepare a draft/], [404, /could not be found/]])("explains HTTP %i", async (status, text) => {
    reply(status, {});
    const user = userEvent.setup();
    render(<InsightsPanel leadId="L1" />);
    await user.click(screen.getByRole("button", { name: "Prepare summary and draft follow-up" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(text));
  });
});

describe("ScoringForm", () => {
  const defaults: ScoringConfig = { consultation: 20, budget: { "Under $5,000": 3, "$50,000 and above": 20 }, timeline: { Flexible: 0, "As soon as possible": 15 }, detailedMessage: 10, hasBrief: 15, serviceChosen: 5, organization: 5, directContact: 5, highFrom: 60, mediumFrom: 35 };

  it("shows every weight and band, with plain-language help", () => {
    render(<ScoringForm initial={defaults} defaults={defaults} />);
    for (const label of ["Asked for a consultation", "Completed the project builder", "Under $5,000", "$50,000 and above", "As soon as possible", "High from this score", "Medium from this score"]) {
      expect(screen.getByLabelText(label)).toBeTruthy();
    }
    expect(screen.getByText(/never which one/)).toBeTruthy();
  });
  it("saves the edited settings and reports how many leads were rescored", async () => {
    reply(200, { data: { rescored: 7 } });
    const user = userEvent.setup();
    render(<ScoringForm initial={defaults} defaults={defaults} />);
    const budget = screen.getByLabelText("$50,000 and above");
    await user.clear(budget); await user.type(budget, "30");
    await user.click(screen.getByRole("button", { name: "Save and rescore all leads" }));
    await waitFor(() => expect(screen.getByRole("status").textContent).toMatch(/7 leads were rescored/));
    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe("/api/admin/scoring");
    expect(init.method).toBe("PUT");
    expect(init.headers["X-Requested-With"]).toBe("pm-admin");
    expect(JSON.parse(init.body).budget["$50,000 and above"]).toBe(30);
    expect(JSON.parse(init.body).consultation).toBe(20);
  });
  it("shows the server's explanation when settings are rejected", async () => {
    reply(422, { error: { message: "with these weights the best possible score is 10, so no lead could ever reach High (60)" } });
    const user = userEvent.setup();
    render(<ScoringForm initial={defaults} defaults={defaults} />);
    await user.click(screen.getByRole("button", { name: "Save and rescore all leads" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/no lead could ever reach High/));
  });
  it("resets to the defaults without saving", async () => {
    const user = userEvent.setup();
    render(<ScoringForm initial={{ ...defaults, consultation: 5 }} defaults={defaults} />);
    expect((screen.getByLabelText("Asked for a consultation") as HTMLInputElement).value).toBe("5");
    await user.click(screen.getByRole("button", { name: "Reset to defaults" }));
    expect((screen.getByLabelText("Asked for a consultation") as HTMLInputElement).value).toBe("20");
    expect(fetchMock).not.toHaveBeenCalled();
  });
});
