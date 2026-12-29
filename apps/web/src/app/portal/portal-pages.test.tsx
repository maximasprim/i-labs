import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, within } from "@testing-library/react";

const h = vi.hoisted(() => ({ portalFetch: vi.fn(), previewInvitation: vi.fn(), token: undefined as string | undefined, dev: false }));
vi.mock("@/lib/portal/api", () => ({ portalFetch: h.portalFetch, previewInvitation: h.previewInvitation }));
vi.mock("next/headers", () => ({ cookies: async () => ({ get: (n: string) => (n === "pm_client" && h.token ? { value: h.token } : undefined) }) }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), refresh: vi.fn() }), notFound: () => { throw new Error("NEXT_NOT_FOUND"); }, redirect: (to: string) => { throw new Error(`REDIRECT ${to}`); } }));
vi.mock("@/lib/admin/auth", () => ({ devLoginEnabled: () => h.dev, supabaseConfigured: () => !h.dev }));

import Login from "./login/page";
import Signup from "./signup/page";
import Accept from "./accept/page";
import PortalApp from "./(app)/layout";
import Projects from "./(app)/page";
import ProjectPage from "./(app)/projects/[id]/page";

const ok = (data: unknown) => ({ status: "ok", data });
const sp = (o: Record<string, string> = {}) => Promise.resolve(o);
beforeEach(() => { h.portalFetch.mockReset(); h.previewInvitation.mockReset(); h.token = undefined; h.dev = false; });
afterEach(cleanup);

describe("sign in", () => {
  it("is a plain form that posts to the portal's own route, with a single h1", async () => {
    render(await Login({ searchParams: sp() }));
    expect(screen.getByRole("heading", { level: 1, name: "Client sign in" })).toBeTruthy();
    const form = screen.getByLabelText("Email").closest("form")!;
    expect(form.getAttribute("action")).toBe("/api/portal/login");
    expect(form.getAttribute("method")).toBe("post");
    expect(screen.getByLabelText("Password")).toBeTruthy();
  });
  it("keeps the invitation to come back to, in the form and in the create-account link", async () => {
    const next = "/portal/accept?token=abc-DEF_123";
    const { container } = render(await Login({ searchParams: sp({ next }) }));
    expect((container.querySelector('input[name="next"]') as HTMLInputElement).value).toBe(next);
    expect(screen.getByRole("link", { name: "Create your account" }).getAttribute("href")).toBe(`/portal/signup?next=${encodeURIComponent(next)}`);
  });
  it("ignores an unsafe next address", async () => {
    const { container } = render(await Login({ searchParams: sp({ next: "https://evil.test" }) }));
    expect((container.querySelector('input[name="next"]') as HTMLInputElement).value).toBe("/portal");
  });
  it("announces problems, never says which of email or password was wrong, and notes an ended session", async () => {
    const { unmount } = render(await Login({ searchParams: sp({ error: "invalid" }) }));
    expect(screen.getByRole("alert").textContent).toBe("Email or password is incorrect.");
    unmount();
    render(await Login({ searchParams: sp({ expired: "1" }) }));
    expect(screen.getByRole("alert").textContent).toMatch(/session ended/);
  });
  it("in development asks for email only and says it is development", async () => {
    h.dev = true;
    render(await Login({ searchParams: sp() }));
    expect(screen.queryByLabelText("Password")).toBeNull();
    expect(screen.getByRole("note").textContent).toMatch(/Development sign-in.*disabled in production/);
  });
});

describe("create an account", () => {
  it("explains that the invited email must be used, and requires a password of 8+", async () => {
    render(await Signup({ searchParams: sp() }));
    expect(screen.getByText(/Use the email address your invitation was sent to/)).toBeTruthy();
    expect(screen.getByLabelText("Password").getAttribute("minlength")).toBe("8");
    expect(screen.getByLabelText("Password").getAttribute("autocomplete")).toBe("new-password");
  });
  it("after sign-up, says to confirm the email and come back to the invitation, without saying whether the address already had an account", async () => {
    render(await Signup({ searchParams: sp({ sent: "1", next: "/portal/accept?token=abc-DEF_123" }) }));
    expect(screen.getByRole("heading", { level: 1, name: "Check your email" })).toBeTruthy();
    expect(screen.getByRole("status").textContent).toMatch(/confirm your email address.*come back to your invitation link/);
    expect(screen.getByRole("link", { name: "Go to sign in" }).getAttribute("href")).toContain("/portal/login?next=");
  });
  it("shows errors", async () => {
    render(await Signup({ searchParams: sp({ error: "password" }) }));
    expect(screen.getByRole("alert").textContent).toBe("Use a password of at least 8 characters.");
  });
});

describe("invitation page", () => {
  const preview = { organizationName: "Acme Clinics", role: "approver", email: "cleo@acme.test" };
  it("says plainly when an invitation is not valid, without saying why", async () => {
    h.previewInvitation.mockResolvedValue({ status: "gone" });
    render(await Accept({ searchParams: sp({ token: "abc" }) }));
    expect(screen.getByRole("heading", { level: 1, name: "This invitation is not valid" })).toBeTruthy();
    expect(screen.getByText(/expired, already been used, or been withdrawn/)).toBeTruthy();
  });
  it("treats a missing token the same way and never calls the API", async () => {
    render(await Accept({ searchParams: sp() }));
    expect(screen.getByRole("heading", { level: 1, name: "This invitation is not valid" })).toBeTruthy();
    expect(h.previewInvitation).not.toHaveBeenCalled();
  });
  it("asks the visitor to try again if the service is unavailable", async () => {
    h.previewInvitation.mockResolvedValue({ status: "unavailable" });
    render(await Accept({ searchParams: sp({ token: "abc" }) }));
    expect(screen.getByRole("alert").textContent).toMatch(/could not check your invitation/);
  });
  it("signed out: shows who invited them and for which address, and offers sign-in or sign-up that return to this invitation", async () => {
    h.previewInvitation.mockResolvedValue(ok(preview));
    render(await Accept({ searchParams: sp({ token: "tok+1" }) }));
    expect(screen.getByRole("heading", { level: 1, name: "Join Acme Clinics" })).toBeTruthy();
    expect(screen.getByText(/invited as/).textContent).toMatch(/approver.*cleo@acme.test/);
    const back = encodeURIComponent("/portal/accept?token=tok%2B1");
    expect(screen.getByRole("link", { name: "Sign in" }).getAttribute("href")).toBe(`/portal/login?next=${back}`);
    expect(screen.getByRole("link", { name: "Create an account" }).getAttribute("href")).toBe(`/portal/signup?next=${back}`);
    expect(screen.queryByLabelText("Your name")).toBeNull();
  });
  it("signed in: shows the join form", async () => {
    h.token = "client-tok";
    h.previewInvitation.mockResolvedValue(ok(preview));
    render(await Accept({ searchParams: sp({ token: "tok" }) }));
    expect(screen.getByLabelText("Your name")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Join Acme Clinics" })).toBeTruthy();
  });
});

describe("portal shell", () => {
  const me = { id: "u1", name: "Ann Client", organizations: [{ organizationId: "o1", organizationName: "Acme Clinics", role: "member" }] };
  it("shows who is signed in, their organization, and a sign-out that posts to the portal route", async () => {
    h.portalFetch.mockResolvedValue(ok(me));
    render(await PortalApp({ children: <p>content</p> }));
    expect(screen.getByText(/Ann Client · Acme Clinics/)).toBeTruthy();
    expect(screen.getByRole("button", { name: "Sign out" }).closest("form")!.getAttribute("action")).toBe("/api/portal/logout");
    expect(screen.getByText("content")).toBeTruthy();
  });
  it("shows the role only for approvers", async () => {
    h.portalFetch.mockResolvedValue(ok({ ...me, organizations: [{ ...me.organizations[0], role: "approver" }] }));
    render(await PortalApp({ children: null }));
    expect(screen.getByText(/Ann Client · Acme Clinics · Approver/)).toBeTruthy();
  });
  it("explains to an account with no organization what to do, and still lets them sign out", async () => {
    h.portalFetch.mockResolvedValue({ status: "no_organization" });
    render(await PortalApp({ children: <p>secret</p> }));
    expect(screen.getByRole("heading", { level: 1, name: "You are not linked to a project yet" })).toBeTruthy();
    expect(screen.queryByText("secret")).toBeNull();
    expect(screen.getByRole("button", { name: "Sign out" })).toBeTruthy();
  });
  it("says so when the portal cannot be loaded, and shows no content", async () => {
    h.portalFetch.mockResolvedValue({ status: "unavailable" });
    render(await PortalApp({ children: <p>secret</p> }));
    expect(screen.getByRole("alert").textContent).toMatch(/could not load your portal/);
    expect(screen.queryByText("secret")).toBeNull();
  });
});

const project = (o = {}) => ({
  id: "p1", organizationId: "o1", organizationName: "Acme Clinics", name: "Website Rebuild", summary: "Faster pages.", status: "active", startsOn: "2026-01-10", targetDate: "2026-06-30",
  managerName: "Pat Manager", milestonesTotal: 3, milestonesDone: 1, createdAt: "", updatedAt: "", milestones: [], updates: [], yourRole: "member", ...o,
});

describe("project list", () => {
  it("shows an empty state that says what will happen", async () => {
    h.portalFetch.mockResolvedValue(ok([]));
    render(await Projects());
    expect(screen.getByText(/There are no projects here yet/)).toBeTruthy();
  });
  it("shows each project as a link with its status in words, progress and target date", async () => {
    h.portalFetch.mockResolvedValue(ok([project(), project({ id: "p2", name: "Mobile App", status: "on_hold" })]));
    render(await Projects());
    const items = screen.getAllByRole("listitem");
    expect(items).toHaveLength(2);
    expect(within(items[0]).getByRole("link").getAttribute("href")).toBe("/portal/projects/p1");
    expect(within(items[0]).getByText("In progress")).toBeTruthy();
    expect(within(items[0]).getByRole("progressbar").getAttribute("aria-valuenow")).toBe("33");
    expect(within(items[0]).getByText("Target date: 30 Jun 2026")).toBeTruthy();
    expect(within(items[1]).getByText("On hold")).toBeTruthy();
  });
  it("says so when projects cannot be loaded", async () => {
    h.portalFetch.mockResolvedValue({ status: "unavailable" });
    render(await Projects());
    expect(screen.getByRole("alert").textContent).toMatch(/could not load your projects/);
  });
});

describe("project page", () => {
  const ms = (o = {}) => ({ id: "m1", title: "Design sign-off", description: "Review the designs.", dueOn: "2026-03-31", status: "awaiting_approval", sortOrder: 10, requiresApproval: true, approvedAt: null, approvedBy: null, approvalComment: null, canApprove: false, ...o });
  const open = async (d: unknown) => { h.portalFetch.mockResolvedValue(ok(d)); render(await ProjectPage({ params: Promise.resolve({ id: "p1" }) })); };

  it("shows the project, dates, manager and progress, with a way back", async () => {
    await open(project());
    expect(screen.getByRole("heading", { level: 1, name: "Website Rebuild" })).toBeTruthy();
    expect(screen.getByText("10 Jan 2026")).toBeTruthy();
    expect(screen.getByText("Pat Manager")).toBeTruthy();
    expect(screen.getByRole("link", { name: "All projects" }).getAttribute("href")).toBe("/portal");
    expect(screen.getByRole("progressbar")).toBeTruthy();
  });
  it("offers Approve only to an approver, only on a milestone that is waiting", async () => {
    await open(project({ yourRole: "approver", milestones: [ms({ canApprove: true }), ms({ id: "m2", title: "Build", status: "in_progress", requiresApproval: false, canApprove: false })] }));
    expect(screen.getAllByRole("button", { name: /^Approve/ })).toHaveLength(1);
    expect(screen.getByRole("button", { name: "Approve Design sign-off" })).toBeTruthy();
  });
  it("tells a plain member that an approver must approve, and gives them no approve button", async () => {
    await open(project({ milestones: [ms({ canApprove: false })] }));
    expect(screen.queryByRole("button", { name: /Approve/ })).toBeNull();
    expect(screen.getByText("An approver in your organization needs to approve this.")).toBeTruthy();
    expect(screen.getByText("Waiting for your approval")).toBeTruthy();
  });
  it("shows an approved milestone as a record: who, when and their comment", async () => {
    await open(project({ milestones: [ms({ status: "approved", approvedBy: "Alex Approver", approvedAt: "2026-03-05T10:00:00Z", approvalComment: "Looks good" })] }));
    expect(screen.getByText(/Approved by/).textContent).toMatch(/Alex Approver.*5 Mar 2026.*Looks good/);
    expect(screen.queryByRole("button", { name: /Approve/ })).toBeNull();
  });
  it("lists published updates newest first, as plain text", async () => {
    await open(project({ updates: [{ id: "u1", title: "Kickoff complete", body: "Line one\n<script>alert(1)</script>", publishedAt: "2026-03-01T09:00:00Z", createdAt: "" }] }));
    expect(screen.getByRole("heading", { level: 3, name: "Kickoff complete" })).toBeTruthy();
    expect(screen.getByText(/<script>alert\(1\)<\/script>/)).toBeTruthy(); // shown as text, never run
    expect(document.querySelector("script")).toBeNull();
  });
  it("has empty states for milestones and updates", async () => {
    await open(project());
    expect(screen.getByText("No milestones have been added yet.")).toBeTruthy();
    expect(screen.getByText("No updates have been shared yet.")).toBeTruthy();
  });
  it("shows the not-found page for another organization's project, exactly as for a missing one", async () => {
    h.portalFetch.mockResolvedValue({ status: "notfound" });
    await expect(ProjectPage({ params: Promise.resolve({ id: "someone-elses" }) })).rejects.toThrow("NEXT_NOT_FOUND");
  });
  it("says so when the project cannot be loaded", async () => {
    h.portalFetch.mockResolvedValue({ status: "unavailable" });
    render(await ProjectPage({ params: Promise.resolve({ id: "p1" }) }));
    expect(screen.getByRole("alert").textContent).toMatch(/could not load this project/);
  });
  it("shows nothing about staff beyond the manager's name", async () => {
    await open(project({ managerName: "Pat Manager" }));
    expect(document.body.textContent).not.toMatch(/managerId|project_manager/);
  });
});
