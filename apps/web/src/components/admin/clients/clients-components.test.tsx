import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

const router = vi.hoisted(() => ({ push: vi.fn(), refresh: vi.fn() }));
vi.mock("next/navigation", () => ({ useRouter: () => router }));
import { OrgCreateForm, OrgEditForm } from "./OrgForms";
import { InvitationList, InviteForm, MembersTable } from "./MembersPanel";
import { NewProjectForm, ProjectEditor } from "./ProjectForms";
import { MilestonesEditor } from "./MilestonesEditor";
import { UpdatesEditor } from "./UpdatesEditor";
import { statusesFor } from "@/lib/admin/clients";

const fetchMock = vi.fn();
const reply = (status: number, body: unknown = {}) => fetchMock.mockResolvedValue({ ok: status >= 200 && status < 300, status, json: async () => body });
const last = () => { const [url, init] = fetchMock.mock.calls.at(-1)!; return { url: url as string, method: init.method as string, body: init.body ? JSON.parse(init.body) : undefined, headers: init.headers as Record<string, string> }; };
beforeEach(() => { fetchMock.mockReset(); router.push.mockReset(); router.refresh.mockReset(); vi.stubGlobal("fetch", fetchMock); vi.stubGlobal("confirm", vi.fn(() => true)); });
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

const managers = [{ id: "mgr-1", name: "Pat Manager", role: "project_manager" }];

describe("organizations", () => {
  it("creates one and opens it", async () => {
    reply(201, { data: { id: "org-9" } });
    const user = userEvent.setup();
    render(<OrgCreateForm />);
    await user.type(screen.getByLabelText("New client organization"), "Acme Clinics");
    await user.click(screen.getByRole("button", { name: "Add organization" }));
    await waitFor(() => expect(router.push).toHaveBeenCalledWith("/admin/clients/org-9"));
    expect(last()).toMatchObject({ url: "/api/admin/portal/organizations", method: "POST", body: { name: "Acme Clinics" } });
    expect(last().headers["X-Requested-With"]).toBe("pm-admin");
  });
  it("shows the problem beside the field", async () => {
    reply(422, { error: { fields: { name: "Enter a name up to 120 characters." } } });
    const user = userEvent.setup();
    render(<OrgCreateForm />);
    await user.click(screen.getByRole("button", { name: "Add organization" }));
    expect((await screen.findByRole("alert")).textContent).toBe("Enter a name up to 120 characters.");
    expect(screen.getByLabelText("New client organization").getAttribute("aria-invalid")).toBe("true");
  });
  it("renames and archives, warning what archiving does", async () => {
    reply(200, { data: {} });
    const user = userEvent.setup();
    render(<OrgEditForm org={{ id: "o1", name: "Acme", slug: "acme", status: "active", memberCount: 2, projectCount: 1, createdAt: "" }} />);
    expect(screen.getByText(/stop seeing their projects and cannot approve anything/)).toBeTruthy();
    await user.selectOptions(screen.getByLabelText("Status"), "archived");
    await user.click(screen.getByRole("button", { name: "Save" }));
    await screen.findByText("Saved.");
    expect(last()).toMatchObject({ url: "/api/admin/portal/organizations/o1", method: "PATCH", body: { name: "Acme", status: "archived" } });
  });
});

describe("inviting people", () => {
  it("shows the invitation link ONCE, with an honest note about email, and can copy it", async () => {
    reply(201, { data: { invitation: { email: "cleo@acme.test" }, acceptUrl: "https://site.test/portal/accept?token=SECRET", emailed: false } });
    const user = userEvent.setup(); // provides a working clipboard
    render(<InviteForm orgId="o1" disabled={false} />);
    await user.type(screen.getByLabelText("Invite by email"), "cleo@acme.test");
    await user.selectOptions(screen.getByLabelText("Role"), "approver");
    await user.click(screen.getByRole("button", { name: "Send invitation" }));
    expect(await screen.findByText(/Email is not set up here, so send them this link yourself/)).toBeTruthy();
    expect((screen.getByLabelText("Invitation link") as HTMLInputElement).value).toBe("https://site.test/portal/accept?token=SECRET");
    expect(screen.getByText(/shown only now and cannot be looked up again/)).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "Copy link" }));
    expect(await navigator.clipboard.readText()).toBe("https://site.test/portal/accept?token=SECRET");
    expect(await screen.findByRole("button", { name: "Copied" })).toBeTruthy();
    expect(last()).toMatchObject({ url: "/api/admin/portal/organizations/o1/invitations", method: "POST", body: { email: "cleo@acme.test", role: "approver" } });
    expect((screen.getByLabelText("Invite by email") as HTMLInputElement).value).toBe(""); // ready for the next one
  });
  it("says when the email was sent, and shows server problems", async () => {
    reply(201, { data: { invitation: { email: "a@b.co" }, acceptUrl: "https://site.test/x", emailed: true } });
    const user = userEvent.setup();
    const { unmount } = render(<InviteForm orgId="o1" disabled={false} />);
    await user.type(screen.getByLabelText("Invite by email"), "a@b.co");
    await user.click(screen.getByRole("button", { name: "Send invitation" }));
    expect(await screen.findByText(/We emailed them the link/)).toBeTruthy();
    unmount();
    reply(409, { error: { message: "An invitation to that address is already open." } });
    render(<InviteForm orgId="o1" disabled={false} />);
    await user.type(screen.getByLabelText("Invite by email"), "a@b.co");
    await user.click(screen.getByRole("button", { name: "Send invitation" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/already open/);
  });
  it("is switched off for an archived organization, with the reason", () => {
    render(<InviteForm orgId="o1" disabled />);
    expect((screen.getByLabelText("Invite by email") as HTMLInputElement).disabled).toBe(true);
    expect(screen.getByText(/archived/)).toBeTruthy();
  });
  it("withdraws an invitation, naming whose it is", async () => {
    reply(204);
    const user = userEvent.setup();
    render(<InvitationList invitations={[{ id: "i1", email: "cleo@acme.test", role: "member", expiresAt: "2026-03-31T00:00:00Z", createdAt: "", expired: false }, { id: "i2", email: "old@acme.test", role: "approver", expiresAt: "2026-01-01T00:00:00Z", createdAt: "", expired: true }]} />);
    expect(screen.getByText(/expired/)).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "Withdraw invitation for cleo@acme.test" }));
    await waitFor(() => expect(router.refresh).toHaveBeenCalled());
    expect(last()).toMatchObject({ url: "/api/admin/portal/invitations/i1", method: "DELETE" });
  });
  it("shows an empty state", () => {
    render(<InvitationList invitations={[]} />);
    expect(screen.getByText("No invitations are waiting.")).toBeTruthy();
  });
});

describe("members", () => {
  const members = [
    { id: "m1", userId: "u1", fullName: "Ann Client", email: "ann@acme.test", role: "member" as const, isActive: true, createdAt: "" },
    { id: "m2", userId: "u2", fullName: "Rex Gone", email: "rex@acme.test", role: "approver" as const, isActive: false, createdAt: "" },
  ];
  it("changes a role, with the person's name in the control's label", async () => {
    reply(200, { data: {} });
    const user = userEvent.setup();
    render(<MembersTable members={members} />);
    await user.selectOptions(screen.getByLabelText("Role for Ann Client"), "approver");
    expect(last()).toMatchObject({ url: "/api/admin/portal/members/m1", method: "PATCH", body: { role: "approver" } });
  });
  it("removes and restores access, and a removed person's role is locked", async () => {
    reply(200, { data: {} });
    const user = userEvent.setup();
    render(<MembersTable members={members} />);
    expect((screen.getByLabelText("Role for Rex Gone") as HTMLSelectElement).disabled).toBe(true);
    await user.click(screen.getByRole("button", { name: "Remove access for Ann Client" }));
    expect(last()).toMatchObject({ url: "/api/admin/portal/members/m1", body: { isActive: false } });
    await user.click(screen.getByRole("button", { name: "Restore access for Rex Gone" }));
    expect(last()).toMatchObject({ url: "/api/admin/portal/members/m2", body: { isActive: true } });
  });
  it("is a proper table with a caption and column headers, and has an empty state", () => {
    const { unmount } = render(<MembersTable members={members} />);
    expect(screen.getAllByRole("columnheader").map((h) => h.textContent)).toEqual(["Name", "Email", "Role", "Access"]);
    expect(screen.getByRole("table", { name: "People in this organization" })).toBeTruthy();
    unmount();
    render(<MembersTable members={[]} />);
    expect(screen.getByText(/Nobody has joined yet/)).toBeTruthy();
  });
});

describe("projects", () => {
  it("creates a project with optional fields left empty as null, and opens it", async () => {
    reply(201, { data: { id: "p9" } });
    const user = userEvent.setup();
    render(<NewProjectForm orgId="o1" managers={managers} disabled={false} />);
    await user.type(screen.getByLabelText("Project name"), "Website rebuild");
    await user.selectOptions(screen.getByLabelText("Project manager"), "mgr-1");
    await user.click(screen.getByRole("button", { name: "Create project" }));
    await waitFor(() => expect(router.push).toHaveBeenCalledWith("/admin/clients/projects/p9"));
    expect(last().body).toEqual({ organizationId: "o1", name: "Website rebuild", summary: "", status: "planning", startsOn: null, targetDate: null, managerId: "mgr-1" });
  });
  it("shows each problem beside its own field", async () => {
    reply(422, { error: { message: "Some details need fixing.", fields: { name: "Enter a name up to 160 characters.", targetDate: "The target date cannot be before the start date." } } });
    const user = userEvent.setup();
    render(<NewProjectForm orgId="o1" managers={managers} disabled={false} />);
    await user.click(screen.getByRole("button", { name: "Create project" }));
    await screen.findByText("The target date cannot be before the start date.");
    expect(screen.getByLabelText("Project name").getAttribute("aria-invalid")).toBe("true");
    expect(screen.getByLabelText("Target date").getAttribute("aria-invalid")).toBe("true");
    expect(screen.getByLabelText("Start date").getAttribute("aria-invalid")).toBe("false");
  });
  it("explains an archived organization instead of offering a form that cannot work", () => {
    render(<NewProjectForm orgId="o1" managers={managers} disabled />);
    expect(screen.queryByLabelText("Project name")).toBeNull();
    expect(screen.getByText(/archived/)).toBeTruthy();
  });
  it("edits a project; an emptied date or manager is sent as an empty string, which clears it", async () => {
    reply(200, { data: {} });
    const user = userEvent.setup();
    render(<ProjectEditor project={{ id: "p1", organizationId: "o1", organizationName: "Acme", name: "Site", summary: "S", status: "active", startsOn: "2026-01-01", targetDate: "2026-06-30", managerId: "mgr-1", managerName: "Pat", milestonesTotal: 0, milestonesDone: 0, createdAt: "", updatedAt: "" }} managers={managers} />);
    expect((screen.getByLabelText("Start date") as HTMLInputElement).value).toBe("2026-01-01");
    await user.clear(screen.getByLabelText("Target date"));
    await user.selectOptions(screen.getByLabelText("Project manager"), "");
    await user.click(screen.getByRole("button", { name: "Save project" }));
    await screen.findByText(/Clients see the change straight away/);
    expect(last()).toMatchObject({ url: "/api/admin/portal/projects/p1", method: "PATCH", body: { name: "Site", status: "active", startsOn: "2026-01-01", targetDate: "", managerId: "" } });
  });
});

describe("milestones", () => {
  const m = (over: Partial<Parameters<typeof MilestonesEditor>[0]["milestones"][number]> = {}) => ({ id: "ms1", title: "Design sign-off", description: "", dueOn: "2026-03-31", status: "upcoming" as const, sortOrder: 10, requiresApproval: true, approvedAt: null, approvedBy: null, approvalComment: null, ...over });

  it("only offers 'awaiting approval' for a milestone that asks for approval, and never 'approved'", () => {
    expect(statusesFor(true)).toEqual(["upcoming", "in_progress", "awaiting_approval", "done"]);
    expect(statusesFor(false)).toEqual(["upcoming", "in_progress", "done"]);
    expect(statusesFor(true)).not.toContain("approved");
  });
  it("adds a milestone", async () => {
    reply(201, { data: {} });
    const user = userEvent.setup();
    render(<MilestonesEditor projectId="p1" milestones={[]} />);
    expect(screen.getByText("No milestones yet.")).toBeTruthy();
    await user.type(screen.getByLabelText("Title"), "Launch");
    await user.click(screen.getByLabelText("The client must approve this milestone"));
    await user.click(screen.getByRole("button", { name: "Add milestone" }));
    await waitFor(() => expect(router.refresh).toHaveBeenCalled());
    expect(last()).toMatchObject({ url: "/api/admin/portal/projects/p1/milestones", method: "POST", body: { title: "Launch", description: "", dueOn: null, status: "upcoming", requiresApproval: true } });
  });
  it("edits one, and unticking approval cannot leave it waiting for approval", async () => {
    reply(200, { data: {} });
    const user = userEvent.setup();
    render(<MilestonesEditor projectId="p1" milestones={[m({ status: "awaiting_approval" })]} />);
    await user.click(screen.getByRole("button", { name: "Edit Design sign-off" }));
    const form = screen.getByRole("form", { name: "Edit Design sign-off" });
    await user.click(within(form).getByLabelText("The client must approve this milestone"));
    expect((within(form).getByLabelText("Status") as HTMLSelectElement).value).toBe("in_progress");
    await user.click(within(form).getByRole("button", { name: "Save" }));
    await waitFor(() => expect(router.refresh).toHaveBeenCalled());
    expect(last()).toMatchObject({ url: "/api/admin/portal/milestones/ms1", method: "PATCH", body: { requiresApproval: false, status: "in_progress", dueOn: "2026-03-31" } });
  });
  it("deletes only after confirmation", async () => {
    reply(204);
    const user = userEvent.setup();
    vi.stubGlobal("confirm", vi.fn(() => false));
    render(<MilestonesEditor projectId="p1" milestones={[m()]} />);
    await user.click(screen.getByRole("button", { name: "Delete Design sign-off" }));
    expect(fetchMock).not.toHaveBeenCalled();
    vi.stubGlobal("confirm", vi.fn(() => true));
    await user.click(screen.getByRole("button", { name: "Delete Design sign-off" }));
    await waitFor(() => expect(last()).toMatchObject({ url: "/api/admin/portal/milestones/ms1", method: "DELETE" }));
  });
  it("shows an approved milestone as a locked record: who, when, and no way to change or delete it", () => {
    render(<MilestonesEditor projectId="p1" milestones={[m({ status: "approved", approvedAt: "2026-03-05T10:00:00Z", approvedBy: "Alex Approver", approvalComment: "Looks good" })]} />);
    expect(screen.getByText(/Approved by/).textContent).toMatch(/Alex Approver.*5 Mar 2026.*Looks good.*cannot be changed or deleted/);
    expect(screen.queryByRole("button", { name: /Edit|Delete/ })).toBeNull();
  });
  it("shows the server's reason when a change is refused", async () => {
    reply(409, { error: { message: "This milestone has been approved by the client and can no longer be changed." } });
    const user = userEvent.setup();
    render(<MilestonesEditor projectId="p1" milestones={[m()]} />);
    await user.click(screen.getByRole("button", { name: "Edit Design sign-off" }));
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/can no longer be changed/);
  });
});

describe("progress updates", () => {
  const u = (over = {}) => ({ id: "u1", title: "Week 1", body: "We started.", publishedAt: null as string | null, createdAt: "", ...over });
  it("saves a draft by default and publishes only on request, saying what each means", async () => {
    reply(201, { data: {} });
    const user = userEvent.setup();
    render(<UpdatesEditor projectId="p1" updates={[]} />);
    expect(screen.getByText(/A draft is visible only to staff/)).toBeTruthy();
    await user.type(screen.getByLabelText("Title"), "Week 1");
    await user.type(screen.getByLabelText("Update"), "We started.");
    await user.click(screen.getByRole("button", { name: "Save as draft" }));
    await waitFor(() => expect(last().body).toEqual({ title: "Week 1", body: "We started.", publish: false }));
    await user.type(screen.getByLabelText("Title"), "Week 2");
    await user.type(screen.getByLabelText("Update"), "More.");
    await user.click(screen.getByRole("button", { name: "Publish now" }));
    await waitFor(() => expect(last().body).toEqual({ title: "Week 2", body: "More.", publish: true }));
  });
  it("marks a draft as not visible to the client, and publishes or takes it back", async () => {
    reply(200, { data: {} });
    const user = userEvent.setup();
    render(<UpdatesEditor projectId="p1" updates={[u(), u({ id: "u2", title: "Week 0", publishedAt: "2026-03-01T09:00:00Z" })]} />);
    expect(screen.getByText("Draft: not visible to the client")).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "Publish Week 1" }));
    expect(last()).toMatchObject({ url: "/api/admin/portal/updates/u1", method: "PATCH", body: { publish: true } });
    await user.click(screen.getByRole("button", { name: "Take back Week 0 to draft" }));
    expect(last()).toMatchObject({ url: "/api/admin/portal/updates/u2", body: { publish: false } });
  });
  it("edits the text and shows server problems", async () => {
    reply(422, { error: { message: "Some details need fixing.", fields: { body: "Write the update, up to 5000 characters." } } });
    const user = userEvent.setup();
    render(<UpdatesEditor projectId="p1" updates={[u()]} />);
    await user.click(screen.getByRole("button", { name: "Edit Week 1" }));
    const form = screen.getByRole("form", { name: "Edit Week 1" });
    await user.clear(within(form).getByLabelText("Update"));
    await user.click(within(form).getByRole("button", { name: "Save" }));
    expect(await screen.findByText("Write the update, up to 5000 characters.")).toBeTruthy();
    expect(last()).toMatchObject({ method: "PATCH", body: { title: "Week 1", body: "" } });
  });
});
