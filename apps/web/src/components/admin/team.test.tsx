import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

const { refresh } = vi.hoisted(() => ({ refresh: vi.fn() }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh, push: vi.fn() }) }));
import { TeamManager, type Member } from "./TeamManager";

const fetchMock = vi.fn();
beforeEach(() => { fetchMock.mockReset(); refresh.mockClear(); vi.stubGlobal("fetch", fetchMock); });
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });
const reply = (status: number, body: unknown) => fetchMock.mockResolvedValue({ ok: status < 400, status, json: async () => body });

const m = (id: string, fullName: string, role: string, isActive = true, lastActive: string | null = null): Member => ({ id, email: `${id}@x.test`, fullName, role, isActive, createdAt: "2026-01-01T00:00:00Z", lastActive });
const members = [m("o1", "Olive Owner", "owner", true, "2026-10-12T09:00:00Z"), m("a1", "Adam Admin", "admin"), m("e1", "Eve Editor", "editor"), m("s1", "Sam Sales", "sales", false)];

describe("TeamManager as an owner", () => {
  it("lists everyone with their email, role, state and last activity", () => {
    render(<TeamManager members={members} meId="o1" meRole="owner" />);
    const rows = screen.getAllByRole("row").slice(1);
    expect(rows).toHaveLength(4);
    expect(within(rows[0]).getByText("You")).toBeTruthy();
    expect(within(rows[0]).getByText(/12 Oct 2026/)).toBeTruthy();
    expect(within(rows[3]).getByText("Deactivated")).toBeTruthy();
    expect(within(rows[1]).getByText("a1@x.test")).toBeTruthy();
    expect(within(rows[2]).getByText("No activity yet")).toBeTruthy();
  });
  it("gives no controls for your own row", () => {
    render(<TeamManager members={members} meId="o1" meRole="owner" />);
    const self = screen.getAllByRole("row")[1];
    expect(within(self).queryByRole("combobox")).toBeNull();
    expect(within(self).queryByRole("button")).toBeNull();
    expect(within(self).getByText(/Ask another owner/)).toBeTruthy();
  });
  it("offers every role and changes one with a single request", async () => {
    reply(200, { data: {} });
    const user = userEvent.setup();
    render(<TeamManager members={members} meId="o1" meRole="owner" />);
    const select = screen.getByRole("combobox", { name: "Role for Eve Editor" }) as HTMLSelectElement;
    expect([...select.options].map((o) => o.value)).toEqual(["owner", "admin", "editor", "sales", "project_manager"]);
    await user.selectOptions(select, "sales");
    await waitFor(() => expect(refresh).toHaveBeenCalled());
    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe("/api/admin/team/e1");
    expect(init.method).toBe("PATCH");
    expect(init.headers["X-Requested-With"]).toBe("pm-admin");
    expect(JSON.parse(init.body)).toEqual({ role: "sales" });
    expect(screen.getByRole("status").textContent).toMatch(/Eve Editor is now sales/);
  });
  it("asks before deactivating, and does nothing if you keep access", async () => {
    reply(200, { data: {} });
    const user = userEvent.setup();
    render(<TeamManager members={members} meId="o1" meRole="owner" />);
    await user.click(screen.getByRole("button", { name: "Deactivate Eve Editor" }));
    expect(screen.getByText(/lose access on their next request/)).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "Keep access" }));
    expect(fetchMock).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "Deactivate Eve Editor" }));
    await user.click(screen.getByRole("button", { name: "Yes, deactivate" }));
    await waitFor(() => expect(JSON.parse(fetchMock.mock.calls[0][1].body)).toEqual({ isActive: false }));
  });
  it("reactivates a deactivated member in one step", async () => {
    reply(200, { data: {} });
    const user = userEvent.setup();
    render(<TeamManager members={members} meId="o1" meRole="owner" />);
    await user.click(screen.getByRole("button", { name: "Reactivate Sam Sales" }));
    await waitFor(() => expect(JSON.parse(fetchMock.mock.calls[0][1].body)).toEqual({ isActive: true }));
  });
  it("shows the server's reason when a change is refused", async () => {
    reply(409, { error: { code: "last_owner", message: "There must always be at least one active owner. Make someone else an owner first." } });
    const user = userEvent.setup();
    render(<TeamManager members={members} meId="a1" meRole="owner" />);
    await user.click(screen.getByRole("button", { name: "Deactivate Olive Owner" }));
    await user.click(screen.getByRole("button", { name: "Yes, deactivate" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/at least one active owner/));
    expect(refresh).not.toHaveBeenCalled();
  });
});

describe("TeamManager as an admin", () => {
  it("only offers editor, sales and project manager, and leaves admins and owners to an owner", () => {
    render(<TeamManager members={members} meId="a1" meRole="admin" />);
    const select = screen.getByRole("combobox", { name: "Role for Eve Editor" }) as HTMLSelectElement;
    expect([...select.options].map((o) => o.value)).toEqual(["editor", "sales", "project_manager"]);
    expect(screen.queryByRole("combobox", { name: "Role for Olive Owner" })).toBeNull();
    expect(screen.getAllByText("Managed by an owner")).toHaveLength(1); // the owner; the admin row is "you"
    expect(screen.getByRole("combobox", { name: "Role for Sam Sales" })).toBeTruthy();
  });
  it("cannot add admins or owners", () => {
    render(<TeamManager members={members} meId="a1" meRole="admin" />);
    const select = screen.getByLabelText("Role") as HTMLSelectElement;
    expect([...select.options].map((o) => o.value)).toEqual(["editor", "sales", "project_manager"]);
  });
});

describe("adding a team member", () => {
  it("explains the Supabase invitation step first", () => {
    render(<TeamManager members={members} meId="o1" meRole="owner" />);
    expect(screen.getByText(/First invite them in Supabase/)).toBeTruthy();
  });
  it("gives access to an existing sign-in account", async () => {
    reply(201, { data: {} });
    const user = userEvent.setup();
    render(<TeamManager members={members} meId="o1" meRole="owner" />);
    await user.type(screen.getByLabelText("Email they sign in with"), "new@x.test");
    await user.type(screen.getByLabelText("Full name"), "Nina New");
    await user.selectOptions(screen.getByLabelText("Role"), "editor");
    await user.click(screen.getByRole("button", { name: "Give access" }));
    await waitFor(() => expect(refresh).toHaveBeenCalled());
    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe("/api/admin/team");
    expect(init.method).toBe("POST");
    expect(JSON.parse(init.body)).toEqual({ email: "new@x.test", fullName: "Nina New", role: "editor" });
    expect(screen.getByRole("status").textContent).toMatch(/Nina New now has editor access/);
  });
  it("says when there is no sign-in account yet", async () => {
    reply(422, { error: { message: "There is no sign-in account with that email.", fields: { email: "No sign-in account with this email yet." } } });
    const user = userEvent.setup();
    render(<TeamManager members={members} meId="o1" meRole="owner" />);
    await user.type(screen.getByLabelText("Email they sign in with"), "ghost@x.test");
    await user.type(screen.getByLabelText("Full name"), "Gus Ghost");
    await user.click(screen.getByRole("button", { name: "Give access" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/No sign-in account with this email yet/));
    expect((screen.getByLabelText("Email they sign in with") as HTMLInputElement).value).toBe("ghost@x.test");
  });
});
