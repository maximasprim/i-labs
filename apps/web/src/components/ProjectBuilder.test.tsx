import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ProjectBuilder } from "./ProjectBuilder";

afterEach(() => { cleanup(); vi.restoreAllMocks(); });

describe("ProjectBuilder wizard", () => {
  it("blocks progress until a project type is chosen", async () => {
    const user = userEvent.setup();
    render(<ProjectBuilder />);
    await user.click(screen.getByRole("button", { name: "Continue" }));
    expect(screen.getByRole("alert").textContent).toMatch(/Choose the closest project type/);
    expect(screen.getByRole("heading", { name: "What are you building?" })).toBeTruthy();
  });

  it("shows only the features for the chosen type and requires goals", async () => {
    const user = userEvent.setup();
    render(<ProjectBuilder />);
    await user.click(screen.getByRole("radio", { name: /AI-powered solution/ }));
    await user.click(screen.getByRole("button", { name: "Continue" }));
    expect(screen.getByText("Chat assistant")).toBeTruthy();
    expect(screen.queryByText("Cart and checkout")).toBeNull();
    await user.click(screen.getByRole("button", { name: "Continue" })); // to goals
    await user.click(screen.getByRole("button", { name: "Continue" })); // goals empty
    expect(screen.getAllByRole("alert").length).toBeGreaterThan(0);
  });

  it("completes the flow, previews a preliminary brief and submits it", async () => {
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, json: async () => ({ data: { reference: "PM-TEST-1" } }) });
    vi.stubGlobal("fetch", fetchMock);
    const user = userEvent.setup();
    render(<ProjectBuilder />);

    await user.click(screen.getByRole("radio", { name: /SaaS product/ }));
    await user.click(screen.getByRole("button", { name: "Continue" }));
    await user.click(screen.getByLabelText("Public API"));
    await user.click(screen.getByLabelText("Web"));
    await user.click(screen.getByRole("button", { name: "Continue" }));
    await user.type(screen.getByLabelText(/What do you want to achieve/), "Launch a billing platform.");
    await user.type(screen.getByLabelText(/Who will use it/), "Clinic managers");
    await user.click(screen.getByRole("button", { name: "Continue" }));
    await user.click(screen.getByLabelText("WhatsApp Business"));
    await user.click(screen.getByRole("button", { name: "Continue" }));
    await user.click(screen.getByRole("button", { name: "Continue" }));

    expect(screen.getByText(/Not a quote/)).toBeTruthy();
    expect(screen.getByText(/Launch a billing platform/, { selector: "pre" })).toBeTruthy();

    await user.click(screen.getByRole("button", { name: "Submit brief" })); // no contact details yet
    expect(fetchMock).not.toHaveBeenCalled();

    await user.type(screen.getByLabelText("Full name"), "Amina Otieno");
    await user.type(screen.getByLabelText("Business email"), "amina@example.com");
    await user.click(screen.getByRole("checkbox", { name: /I agree/ }));
    await user.click(screen.getByRole("button", { name: "Request a consultation" }));

    await waitFor(() => expect(screen.getByText("PM-TEST-1")).toBeTruthy());
    const sent = JSON.parse(fetchMock.mock.calls[0][1].body);
    expect(sent.category).toBe("saas");
    expect(sent.requestConsultation).toBe(true);
    expect(sent.features).toEqual(["Public API"]);
    expect(sent.integrations).toEqual(["WhatsApp Business"]);
  });

  it("shows a server error without losing the form", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: false, json: async () => ({ error: { message: "We could not save your brief." } }) }));
    const user = userEvent.setup();
    render(<ProjectBuilder />);
    await user.click(screen.getByRole("radio", { name: /Mobile app/ }));
    for (let i = 0; i < 2; i++) await user.click(screen.getByRole("button", { name: "Continue" }));
    await user.type(screen.getByLabelText(/What do you want to achieve/), "Field data capture app.");
    await user.type(screen.getByLabelText(/Who will use it/), "Field officers");
    for (let i = 0; i < 3; i++) await user.click(screen.getByRole("button", { name: "Continue" }));
    await user.type(screen.getByLabelText("Full name"), "Amina Otieno");
    await user.type(screen.getByLabelText("Business email"), "amina@example.com");
    await user.click(screen.getByRole("checkbox", { name: /I agree/ }));
    await user.click(screen.getByRole("button", { name: "Submit brief" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/could not save/));
    expect((screen.getByLabelText("Full name") as HTMLInputElement).value).toBe("Amina Otieno");
  });
});
