import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

const router = vi.hoisted(() => ({ push: vi.fn(), refresh: vi.fn() }));
vi.mock("next/navigation", () => ({ useRouter: () => router }));
import { ApproveMilestone } from "./ApproveMilestone";
import { AcceptInvitation } from "./AcceptInvitation";
import { ProgressBar } from "./ProgressBar";
import { StatusBadge } from "./StatusBadge";

const fetchMock = vi.fn();
const reply = (status: number, body: unknown) => fetchMock.mockResolvedValue({ ok: status >= 200 && status < 300, status, json: async () => body });
beforeEach(() => { fetchMock.mockReset(); router.push.mockReset(); router.refresh.mockReset(); vi.stubGlobal("fetch", fetchMock); });
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

describe("approving a milestone", () => {
  it("is a deliberate two-step action that says it is recorded against you", async () => {
    const user = userEvent.setup();
    render(<ApproveMilestone milestoneId="m1" title="Design sign-off" />);
    expect(screen.queryByRole("textbox")).toBeNull();
    await user.click(screen.getByRole("button", { name: "Approve Design sign-off" }));
    expect(screen.getByText(/recorded against your name and cannot be undone/)).toBeTruthy();
    expect(fetchMock).not.toHaveBeenCalled(); // nothing is sent until they confirm
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.getByRole("button", { name: "Approve Design sign-off" })).toBeTruthy();
  });
  it("sends the comment through the portal proxy with the anti-forgery header, then refreshes the page", async () => {
    reply(200, { data: { status: "approved" } });
    const user = userEvent.setup();
    render(<ApproveMilestone milestoneId="m1" title="Design sign-off" />);
    await user.click(screen.getByRole("button", { name: "Approve Design sign-off" }));
    await user.type(screen.getByLabelText("Comment (optional)"), "  Looks good  ");
    await user.click(screen.getByRole("button", { name: "Confirm approval" }));
    await waitFor(() => expect(router.refresh).toHaveBeenCalled());
    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe("/api/portal/milestones/m1/approve");
    expect(init.method).toBe("POST");
    expect(init.headers["X-Requested-With"]).toBe("pm-portal");
    expect(JSON.parse(init.body)).toEqual({ comment: "Looks good" });
  });
  it("explains a refusal in the server's words, and refreshes when the state changed under them", async () => {
    reply(409, { error: { code: "conflict", message: "This milestone has already been approved." } });
    const user = userEvent.setup();
    render(<ApproveMilestone milestoneId="m1" title="Design sign-off" />);
    await user.click(screen.getByRole("button", { name: "Approve Design sign-off" }));
    await user.click(screen.getByRole("button", { name: "Confirm approval" }));
    expect((await screen.findByRole("alert")).textContent).toBe("This milestone has already been approved.");
    expect(router.refresh).toHaveBeenCalled();
  });
  it("tells them plainly when the server cannot be reached, and lets them retry", async () => {
    fetchMock.mockRejectedValue(new Error("offline"));
    const user = userEvent.setup();
    render(<ApproveMilestone milestoneId="m1" title="Design sign-off" />);
    await user.click(screen.getByRole("button", { name: "Approve Design sign-off" }));
    await user.click(screen.getByRole("button", { name: "Confirm approval" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/could not reach/i);
    expect((screen.getByRole("button", { name: "Confirm approval" }) as HTMLButtonElement).disabled).toBe(false);
  });
  it("sends an ended session back to sign in", async () => {
    reply(401, {});
    const loc = { href: "" }; vi.stubGlobal("location", loc);
    const user = userEvent.setup();
    render(<ApproveMilestone milestoneId="m1" title="Design sign-off" />);
    await user.click(screen.getByRole("button", { name: "Approve Design sign-off" }));
    await user.click(screen.getByRole("button", { name: "Confirm approval" }));
    await waitFor(() => expect(loc.href).toBe("/portal/login?expired=1"));
  });
});

describe("accepting an invitation", () => {
  it("asks for a name before sending anything, and shows the server's field message", async () => {
    reply(422, { error: { code: "validation_failed", fields: { fullName: "Enter your name (up to 120 characters)." } } });
    const user = userEvent.setup();
    render(<AcceptInvitation token="tok" organizationName="Acme" />);
    await user.click(screen.getByRole("button", { name: "Join Acme" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/Enter your name/);
    expect(screen.getByLabelText("Your name").getAttribute("aria-invalid")).toBe("true");
  });
  it("sends the secret and the name, then goes to the portal", async () => {
    reply(200, { data: { organizationName: "Acme" } });
    const user = userEvent.setup();
    render(<AcceptInvitation token="the-secret" organizationName="Acme" />);
    await user.type(screen.getByLabelText("Your name"), "  Cleo New ");
    await user.click(screen.getByRole("button", { name: "Join Acme" }));
    await waitFor(() => expect(router.push).toHaveBeenCalledWith("/portal"));
    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe("/api/portal/invitations/accept");
    expect(JSON.parse(init.body)).toEqual({ token: "the-secret", fullName: "Cleo New" });
  });
  it("shows why the wrong account was refused", async () => {
    reply(403, { error: { code: "forbidden", message: "Sign in with the email address this invitation was sent to, and confirm it first." } });
    const user = userEvent.setup();
    render(<AcceptInvitation token="tok" organizationName="Acme" />);
    await user.type(screen.getByLabelText("Your name"), "Someone");
    await user.click(screen.getByRole("button", { name: "Join Acme" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/email address this invitation was sent to/);
    expect(router.push).not.toHaveBeenCalled();
  });
  it("returns to this same invitation after a re-sign-in, with the secret preserved", async () => {
    reply(401, {});
    const loc = { href: "" }; vi.stubGlobal("location", loc);
    const user = userEvent.setup();
    render(<AcceptInvitation token="a b+c" organizationName="Acme" />);
    await user.type(screen.getByLabelText("Your name"), "X");
    await user.click(screen.getByRole("button", { name: "Join Acme" }));
    await waitFor(() => expect(loc.href).toBe(`/portal/login?expired=1&next=${encodeURIComponent("/portal/accept?token=a%20b%2Bc")}`));
  });
});

describe("progress and status", () => {
  it("announces progress to assistive technology in words", () => {
    render(<ProgressBar done={2} total={5} />);
    const bar = screen.getByRole("progressbar", { name: "Project progress" });
    expect(bar.getAttribute("aria-valuenow")).toBe("40");
    expect(bar.getAttribute("aria-valuetext")).toBe("2 of 5 milestones complete");
    expect(screen.getByText("2 of 5 milestones complete")).toBeTruthy();
  });
  it("handles no milestones and a single one", () => {
    const { rerender } = render(<ProgressBar done={0} total={0} />);
    expect(screen.getByText("No milestones yet")).toBeTruthy();
    rerender(<ProgressBar done={1} total={1} />);
    expect(screen.getByText("1 of 1 milestone complete")).toBeTruthy();
  });
  it("always shows the status in words, never colour alone", () => {
    render(<StatusBadge status="awaiting_approval" label="Waiting for your approval" />);
    expect(screen.getByText("Waiting for your approval")).toBeTruthy();
  });
});
