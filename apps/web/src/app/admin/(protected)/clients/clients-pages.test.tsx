import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, within } from "@testing-library/react";

const h = vi.hoisted(() => ({ adminFetch: vi.fn() }));
vi.mock("@/lib/admin/api", () => ({ adminFetch: h.adminFetch }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), refresh: vi.fn() }), notFound: () => { throw new Error("NEXT_NOT_FOUND"); } }));

import Clients from "./page";
import ClientOrg from "./[id]/page";
import ClientProject from "./projects/[id]/page";

const ok = (data: unknown, meta?: unknown) => ({ status: "ok", data, meta });
const sp = (o: Record<string, string> = {}) => Promise.resolve(o);
const org = (o = {}) => ({ id: "o1", name: "Acme Clinics", slug: "acme-clinics", status: "active", memberCount: 2, projectCount: 1, createdAt: "", members: [], invitations: [], ...o });
const managers = [{ id: "m1", name: "Pat Manager", role: "project_manager" }];
const proj = (o = {}) => ({ id: "p1", organizationId: "o1", organizationName: "Acme Clinics", name: "Website Rebuild", summary: "", status: "active", startsOn: null, targetDate: "2026-06-30", managerId: "m1", managerName: "Pat Manager", milestonesTotal: 4, milestonesDone: 1, createdAt: "", updatedAt: "", milestones: [], updates: [], ...o });
beforeEach(() => { h.adminFetch.mockReset(); });
afterEach(cleanup);

describe("clients list", () => {
  it("lists organizations as a table of links, with counts, and the form to add one", async () => {
    h.adminFetch.mockResolvedValue(ok([{ ...org(), memberCount: 3, projectCount: 2 }, org({ id: "o2", name: "Old Co", status: "archived" })], { page: 1, pageSize: 20, total: 2 }));
    render(await Clients({ searchParams: sp() }));
    expect(screen.getByRole("heading", { level: 1, name: "Clients" })).toBeTruthy();
    expect(screen.getByLabelText("New client organization")).toBeTruthy();
    expect(screen.getByRole("table", { name: "Client organizations" })).toBeTruthy();
    expect(screen.getByRole("link", { name: "Acme Clinics" }).getAttribute("href")).toBe("/admin/clients/o1");
    expect(within(screen.getByRole("table", { name: "Client organizations" })).getByText("Archived")).toBeTruthy();
    expect(screen.getByRole("heading", { level: 2, name: "Organizations (2)" })).toBeTruthy();
  });
  it("passes the search and status filters to the API", async () => {
    h.adminFetch.mockResolvedValue(ok([], { page: 1, pageSize: 20, total: 0 }));
    render(await Clients({ searchParams: sp({ q: "acme", status: "archived", page: "1" }) }));
    expect(h.adminFetch).toHaveBeenCalledWith("/portal/organizations", { q: "acme", status: "archived", page: "1", pageSize: "20" });
    expect(screen.getByText("No organizations match.")).toBeTruthy();
    expect((screen.getByLabelText("Search by name") as HTMLInputElement).value).toBe("acme");
  });
  it("shows the first-run message when there are none", async () => {
    h.adminFetch.mockResolvedValue(ok([], { page: 1, pageSize: 20, total: 0 }));
    render(await Clients({ searchParams: sp() }));
    expect(screen.getByText(/No organizations yet. Add the first one above./)).toBeTruthy();
  });
  it("paginates with links that keep the filters", async () => {
    h.adminFetch.mockResolvedValue(ok([org()], { page: 2, pageSize: 20, total: 45 }));
    render(await Clients({ searchParams: sp({ q: "a", page: "2" }) }));
    expect(screen.getByText("Page 2 of 3")).toBeTruthy();
    expect(screen.getByRole("link", { name: "Previous" }).getAttribute("href")).toBe("?q=a&page=1");
    expect(screen.getByRole("link", { name: "Next" }).getAttribute("href")).toBe("?q=a&page=3");
  });
  it("explains a lack of permission and an unavailable service", async () => {
    h.adminFetch.mockResolvedValue({ status: "forbidden" });
    const a = render(await Clients({ searchParams: sp() }));
    expect(a.container.textContent).toMatch(/permission|access/i);
    a.unmount();
    h.adminFetch.mockResolvedValue({ status: "unavailable" });
    const b = render(await Clients({ searchParams: sp() }));
    expect(b.container.textContent).not.toBe("");
  });
});

describe("organization page", () => {
  const load = (o: unknown, projects: unknown[] = [], mgrs = managers) => h.adminFetch.mockImplementation(async (path: string) => {
    if (path.startsWith("/portal/organizations/")) return o;
    if (path === "/portal/projects") return ok(projects, { page: 1, pageSize: 100, total: projects.length });
    if (path === "/portal/managers") return ok(mgrs);
    return { status: "unavailable" };
  });
  it("shows projects, people and settings as separate labelled sections", async () => {
    load(ok(org({ members: [{ id: "m1", userId: "u1", fullName: "Ann Client", email: "ann@acme.test", role: "member", isActive: true, createdAt: "" }], invitations: [{ id: "i1", email: "cleo@acme.test", role: "approver", expiresAt: "2026-03-31T00:00:00Z", createdAt: "", expired: false }] })), [proj()]);
    render(await ClientOrg({ params: Promise.resolve({ id: "o1" }) }));
    expect(screen.getByRole("heading", { level: 1, name: "Acme Clinics" })).toBeTruthy();
    for (const name of ["Projects", "People", "Organization settings"]) expect(screen.getByRole("heading", { level: 2, name })).toBeTruthy();
    expect(screen.getByRole("link", { name: "Website Rebuild" }).getAttribute("href")).toBe("/admin/clients/projects/p1");
    expect(screen.getByText(/1 of 4 milestones complete/)).toBeTruthy();
    expect(screen.getByRole("link", { name: "All clients" }).getAttribute("href")).toBe("/admin/clients");
    expect(screen.getByText("Ann Client")).toBeTruthy();
    expect(screen.getByText(/cleo@acme.test/)).toBeTruthy();
    expect(screen.getByLabelText("Invite by email")).toBeTruthy();
  });
  it("says an archived organization's members cannot see their projects, and switches off inviting and adding projects", async () => {
    load(ok(org({ status: "archived" })));
    render(await ClientOrg({ params: Promise.resolve({ id: "o1" }) }));
    expect(screen.getByText(/Archived: members cannot see their projects/)).toBeTruthy();
    expect((screen.getByLabelText("Invite by email") as HTMLInputElement).disabled).toBe(true);
  });
  it("shows the not-found page for an unknown organization", async () => {
    load({ status: "notfound" });
    await expect(ClientOrg({ params: Promise.resolve({ id: "nope" }) })).rejects.toThrow("NEXT_NOT_FOUND");
  });
  it("handles no projects", async () => {
    load(ok(org({ projectCount: 0 })), []);
    render(await ClientOrg({ params: Promise.resolve({ id: "o1" }) }));
    expect(screen.getByText("No projects yet.")).toBeTruthy();
  });
});

describe("project page", () => {
  const load = (p: unknown) => h.adminFetch.mockImplementation(async (path: string) => (path === "/portal/managers" ? ok(managers) : p));
  it("shows details, milestones and updates, with drafts clearly marked", async () => {
    load(ok(proj({
      milestones: [{ id: "ms1", title: "Design sign-off", description: "", dueOn: "2026-03-31", status: "awaiting_approval", sortOrder: 10, requiresApproval: true, approvedAt: null, approvedBy: null, approvalComment: null }],
      updates: [{ id: "u1", title: "Internal draft", body: "Not ready", publishedAt: null, createdAt: "" }],
    })));
    render(await ClientProject({ params: Promise.resolve({ id: "p1" }) }));
    expect(screen.getByRole("heading", { level: 1, name: "Website Rebuild" })).toBeTruthy();
    expect(screen.getByRole("link", { name: "Acme Clinics" }).getAttribute("href")).toBe("/admin/clients/o1");
    for (const name of ["Details", "Milestones", "Progress updates"]) expect(screen.getByRole("heading", { level: 2, name })).toBeTruthy();
    expect(screen.getByText("Awaiting client approval")).toBeTruthy(); // staff wording, not the client's
    expect(screen.getByText("Draft: not visible to the client")).toBeTruthy();
    expect(screen.getByRole("progressbar")).toBeTruthy();
  });
  it("shows the not-found page, and handles a missing permission", async () => {
    load({ status: "notfound" });
    await expect(ClientProject({ params: Promise.resolve({ id: "x" }) })).rejects.toThrow("NEXT_NOT_FOUND");
    load({ status: "forbidden" });
    const r = render(await ClientProject({ params: Promise.resolve({ id: "x" }) }));
    expect(r.container.textContent).toMatch(/permission|access/i);
  });
});
