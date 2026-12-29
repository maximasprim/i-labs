import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

const { push, refresh } = vi.hoisted(() => ({ push: vi.fn(), refresh: vi.fn() }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push, refresh }) }));

import { EntityForm } from "./EntityForm";
import { entities, fromRecord, toPayload } from "@/lib/admin/entities";

const fetchMock = vi.fn();
beforeEach(() => { fetchMock.mockReset(); push.mockClear(); refresh.mockClear(); vi.stubGlobal("fetch", fetchMock); });
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });
const reply = (status: number, body: unknown) => fetchMock.mockResolvedValue({ ok: status < 400, status, json: async () => body });

// The names the API accepts for each content type (see docs/openapi.yaml). If the API changes, this list and the form must change together.
const API_FIELDS = {
  services: ["slug", "title", "summary", "category", "problem", "solution", "deliverables", "technologies", "featured", "sortOrder", "status"],
  industries: ["slug", "name", "summary", "needs", "serviceSlugs", "sortOrder", "status"],
  faqs: ["serviceSlug", "question", "answer", "sortOrder", "status"],
  technologies: ["name", "category", "sortOrder", "status"],
} as const;

describe("the new content editors", () => {
  it.each(Object.entries(API_FIELDS))("%s: every form field is a field the API accepts, and every API field has a form field", (key, apiFields) => {
    const names = entities[key as keyof typeof API_FIELDS].fields.map((f) => f.name).sort();
    expect(names).toEqual([...apiFields].sort());
  });
  it.each(Object.keys(API_FIELDS))("%s: a new one starts as a draft, so nothing goes live by accident", (key) => {
    expect(entities[key as keyof typeof API_FIELDS].defaults.status).toBe("draft");
  });
  it("only services and industries have a page of their own to link to", () => {
    expect(entities.services.publicPath?.("x")).toBe("/services/x");
    expect(entities.industries.publicPath?.("x")).toBe("/industries/x");
    expect(entities.faqs.publicPath).toBeUndefined();
    expect(entities.technologies.publicPath).toBeUndefined();
  });

  it("converts a service form to the API's shape, with the checkbox as a real boolean", () => {
    const values = { ...entities.services.defaults, title: "My service", category: "Build", summary: "A summary long enough.", deliverables: "One\n  Two  \n\nThree", technologies: "Go, Rust ,", featured: "true", sortOrder: "42" };
    const body = toPayload(entities.services, values);
    expect(body).toMatchObject({ title: "My service", deliverables: ["One", "Two", "Three"], technologies: ["Go", "Rust"], featured: true, sortOrder: 42, status: "draft" });
    expect(toPayload(entities.services, { ...values, featured: "false" }).featured).toBe(false);
    expect(toPayload(entities.services, { ...values, featured: "" }).featured).toBe(false);
  });
  it("turns an API record back into form text, including a ticked checkbox and a blank general-question scope", () => {
    const svc = fromRecord(entities.services, { title: "T", deliverables: ["A", "B"], technologies: ["Go"], featured: true, sortOrder: 7, status: "published", problem: "P" });
    expect(svc).toMatchObject({ title: "T", deliverables: "A\nB", technologies: "Go", featured: "true", sortOrder: "7", status: "published" });
    expect(fromRecord(entities.services, { featured: false }).featured).toBe("false");
    expect(fromRecord(entities.faqs, { question: "Q?", serviceSlug: "", status: "draft" }).serviceSlug).toBe("");
    expect(fromRecord(entities.industries, { serviceSlugs: ["a", "b"] }).serviceSlugs).toBe("a, b");
  });
  it("round-trips: what comes from the API and goes back unchanged is the same record", () => {
    const rec = { slug: "s", title: "Title", summary: "A summary long enough.", category: "Build", problem: "P", solution: "S", deliverables: ["A", "B"], technologies: ["Go", "Rust"], featured: true, sortOrder: 9, status: "published" };
    expect(toPayload(entities.services, fromRecord(entities.services, rec))).toEqual(rec);
  });
});

describe("the service form", () => {
  it("shows the featured checkbox with its label and help, and sends it when ticked", async () => {
    reply(201, { data: { id: "new-id" } });
    const user = userEvent.setup();
    render(<EntityForm entityKey="services" initial={entities.services.defaults} />);
    const box = screen.getByLabelText("Show on the home page") as HTMLInputElement;
    expect(box.type).toBe("checkbox");
    expect(box.checked).toBe(false);
    await user.type(screen.getByLabelText(/^Service name/), "Brand new service");
    await user.type(screen.getByLabelText(/^Category/), "Build");
    await user.type(screen.getByLabelText(/^Summary/), "A summary that is long enough.");
    await user.click(box);
    expect(box.checked).toBe(true);
    await user.click(screen.getByRole("button", { name: "Create service" }));
    await waitFor(() => expect(push).toHaveBeenCalledWith("/admin/services/new-id?saved=1"));
    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe("/api/admin/services");
    expect(init.method).toBe("POST");
    expect(init.headers["X-Requested-With"]).toBe("pm-admin");
    expect(JSON.parse(init.body)).toMatchObject({ title: "Brand new service", category: "Build", featured: true, status: "draft" });
  });
  it("shows the checkbox unticked unless the value is exactly true, even from a blank or odd value", () => {
    for (const v of ["", "false", "no", "TRUE"]) {
      render(<EntityForm entityKey="services" initial={{ ...entities.services.defaults, featured: v }} />);
      expect((screen.getByLabelText("Show on the home page") as HTMLInputElement).checked, JSON.stringify(v)).toBe(false);
      cleanup();
    }
  });
  it("shows an existing service's ticked checkbox, and saves it with PUT", async () => {
    reply(200, { data: { id: "abc" } });
    const user = userEvent.setup();
    render(<EntityForm entityKey="services" id="abc" initial={{ ...entities.services.defaults, title: "Existing", category: "Build", summary: "A summary that is long enough.", featured: "true" }} />);
    const box = screen.getByLabelText("Show on the home page") as HTMLInputElement;
    expect(box.checked).toBe(true);
    await user.click(box);
    await user.click(screen.getByRole("button", { name: /^Save/ }));
    await waitFor(() => expect(fetchMock).toHaveBeenCalled());
    expect(fetchMock.mock.calls[0][0]).toBe("/api/admin/services/abc");
    expect(fetchMock.mock.calls[0][1].method).toBe("PUT");
    expect(JSON.parse(fetchMock.mock.calls[0][1].body).featured).toBe(false);
  });
  it("puts the API's complaint next to the field it is about, and does not leave the page", async () => {
    reply(422, { error: { code: "validation_failed", message: "Some fields need attention.", fields: { problem: "Describe the problem before publishing." } } });
    const user = userEvent.setup();
    render(<EntityForm entityKey="services" initial={{ ...entities.services.defaults, title: "Ready", category: "Build", summary: "A summary that is long enough.", status: "published" }} />);
    await user.click(screen.getByRole("button", { name: "Create service" }));
    const field = await screen.findByLabelText("The problem");
    await waitFor(() => expect(field.getAttribute("aria-invalid")).toBe("true"));
    expect(screen.getByText("Describe the problem before publishing.")).toBeTruthy();
    expect(push).not.toHaveBeenCalled();
  });
  it("shows a clear message when the address is already used", async () => {
    reply(409, { error: { code: "slug_taken", message: "That web address is already used." } });
    const user = userEvent.setup();
    render(<EntityForm entityKey="technologies" initial={{ ...entities.technologies.defaults, name: "Go", category: "Backend" }} />);
    await user.click(screen.getByRole("button", { name: "Create technology" }));
    expect((await screen.findAllByText(/already used/i)).length).toBeGreaterThan(0);
    expect(push).not.toHaveBeenCalled();
  });
});
