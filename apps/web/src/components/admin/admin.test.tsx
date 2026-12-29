import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

const { push, refresh } = vi.hoisted(() => ({ push: vi.fn(), refresh: vi.fn() }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push, refresh }) }));

import { EntityForm } from "./EntityForm";
import { LeadControls, NoteForm } from "./LeadControls";
import { entities } from "@/lib/admin/entities";

const fetchMock = vi.fn();
beforeEach(() => { fetchMock.mockReset(); push.mockClear(); refresh.mockClear(); vi.stubGlobal("fetch", fetchMock); });
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

const reply = (status: number, body: unknown) => fetchMock.mockResolvedValue({ ok: status < 400, status, json: async () => body });

describe("EntityForm", () => {
  it("creates an article, sending the CSRF header and converted fields, then opens it", async () => {
    reply(201, { data: { id: "abc" } });
    const user = userEvent.setup();
    render(<EntityForm entityKey="articles" initial={entities.articles.defaults} />);
    await user.type(screen.getByLabelText(/^Title/), "Hello world");
    await user.type(screen.getByLabelText("Tags"), "AI, Security");
    await user.click(screen.getByRole("button", { name: "Create article" }));
    await waitFor(() => expect(push).toHaveBeenCalledWith("/admin/articles/abc?saved=1"));
    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe("/api/admin/articles");
    expect(init.method).toBe("POST");
    expect(init.headers["X-Requested-With"]).toBe("pm-admin");
    const body = JSON.parse(init.body);
    expect(body.title).toBe("Hello world");
    expect(body.tags).toEqual(["AI", "Security"]);
    expect(body.status).toBe("draft");
  });

  it("updates with PUT and confirms", async () => {
    reply(200, { data: { id: "abc" } });
    const user = userEvent.setup();
    render(<EntityForm entityKey="projects" id="abc" initial={{ ...entities.projects.defaults, name: "Demo" }} />);
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    await waitFor(() => expect(screen.getByRole("status").textContent).toMatch(/Saved/));
    expect(fetchMock.mock.calls[0][0]).toBe("/api/admin/projects/abc");
    expect(fetchMock.mock.calls[0][1].method).toBe("PUT");
    expect(refresh).toHaveBeenCalled();
  });

  it("shows server field errors next to the fields and keeps what was typed", async () => {
    reply(422, { error: { message: "Some fields need attention.", fields: { title: "Enter a title of 3 to 200 characters.", bodyMd: "Write the article before publishing it." } } });
    const user = userEvent.setup();
    render(<EntityForm entityKey="articles" initial={entities.articles.defaults} />);
    await user.type(screen.getByLabelText(/^Title/), "ab");
    await user.click(screen.getByRole("button", { name: "Create article" }));
    await waitFor(() => expect(screen.getByText("Write the article before publishing it.")).toBeTruthy());
    const title = screen.getByLabelText(/^Title/) as HTMLInputElement;
    expect(title.value).toBe("ab");
    expect(title.getAttribute("aria-invalid")).toBe("true");
    expect(title.getAttribute("aria-describedby")).toContain("f-title-err");
    expect(push).not.toHaveBeenCalled();
  });

  it("shows a message when the server cannot be reached", async () => {
    fetchMock.mockRejectedValue(new Error("offline"));
    const user = userEvent.setup();
    render(<EntityForm entityKey="products" initial={entities.products.defaults} />);
    await user.click(screen.getByRole("button", { name: "Create product" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/could not reach/));
  });
});

describe("LeadControls", () => {
  const staff = [{ id: "me", name: "Me" }, { id: "other", name: "Other Person" }];
  const lead = { id: "L1", status: "new", assignedTo: null, followUpAt: null };

  it("sends only the changes the user made, with null for cleared fields", async () => {
    reply(200, { data: {} });
    const user = userEvent.setup();
    render(<LeadControls lead={lead} staff={staff} meId="me" role="admin" />);
    await user.selectOptions(screen.getByLabelText("Status"), "contacted");
    await user.selectOptions(screen.getByLabelText("Assigned to"), "other");
    await user.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(refresh).toHaveBeenCalled());
    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe("/api/admin/leads/L1");
    expect(init.method).toBe("PATCH");
    expect(JSON.parse(init.body)).toEqual({ status: "contacted", assignedTo: "other", followUpAt: null });
  });

  it("only offers sales staff themselves as an assignee", () => {
    render(<LeadControls lead={lead} staff={staff} meId="me" role="sales" />);
    const opts = Array.from((screen.getByLabelText("Assigned to") as HTMLSelectElement).options).map((o) => o.textContent);
    expect(opts).toEqual(["Unassigned", "Me"]);
  });

  it("converts the follow-up time to UTC and shows API errors", async () => {
    reply(403, { error: { message: "Sales staff can only assign leads to themselves." } });
    const user = userEvent.setup();
    render(<LeadControls lead={lead} staff={staff} meId="me" role="admin" />);
    await user.type(screen.getByLabelText("Follow up (UTC)"), "2026-11-02T09:30");
    await user.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/only assign leads to themselves/));
    expect(JSON.parse(fetchMock.mock.calls[0][1].body).followUpAt).toBe("2026-11-02T09:30:00.000Z");
  });
});

describe("NoteForm", () => {
  it("is disabled until there is text, then posts and clears", async () => {
    reply(201, { data: {} });
    const user = userEvent.setup();
    render(<NoteForm leadId="L1" />);
    const btn = screen.getByRole("button", { name: "Add note" }) as HTMLButtonElement;
    expect(btn.disabled).toBe(true);
    await user.type(screen.getByLabelText("Add an internal note"), "Called, wants a demo.");
    await user.click(btn);
    await waitFor(() => expect(refresh).toHaveBeenCalled());
    expect(fetchMock.mock.calls[0][0]).toBe("/api/admin/leads/L1/notes");
    expect(JSON.parse(fetchMock.mock.calls[0][1].body)).toEqual({ body: "Called, wants a demo." });
    expect((screen.getByLabelText("Add an internal note") as HTMLTextAreaElement).value).toBe("");
  });
});
