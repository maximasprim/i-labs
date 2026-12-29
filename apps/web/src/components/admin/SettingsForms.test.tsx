import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { CompanyForm, NotificationsForm } from "./SettingsForms";
import { emptyCompany } from "@/lib/admin/settings";

const fetchMock = vi.fn();
const reply = (status: number, body: unknown) => fetchMock.mockResolvedValue({ ok: status >= 200 && status < 300, status, json: async () => body });
beforeEach(() => { fetchMock.mockReset(); vi.stubGlobal("fetch", fetchMock); });
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

describe("company details form", () => {
  it("starts from what is saved and sends all of it, with the anti-forgery header, to the right place", async () => {
    reply(200, { data: {} });
    const user = userEvent.setup();
    render(<CompanyForm initial={{ ...emptyCompany, email: "old@example.com" }} />);
    expect((screen.getByLabelText("Contact email") as HTMLInputElement).value).toBe("old@example.com");
    await user.clear(screen.getByLabelText("Contact email"));
    await user.type(screen.getByLabelText("Contact email"), "hello@example.com");
    await user.type(screen.getByLabelText("Phone"), "+254 700 000000");
    await user.type(screen.getByLabelText("LinkedIn"), "https://www.linkedin.com/company/primus");
    await user.click(screen.getByRole("button", { name: "Save company details" }));
    await screen.findByText(/Saved/);
    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe("/api/admin/settings/company");
    expect(init.method).toBe("PUT");
    expect(init.headers["X-Requested-With"]).toBe("pm-admin");
    expect(JSON.parse(init.body)).toEqual({ email: "hello@example.com", phone: "+254 700 000000", address: "", social: { linkedin: "https://www.linkedin.com/company/primus", github: "", x: "" } });
  });
  it("shows each problem beside its own field, announces it, and keeps what was typed", async () => {
    reply(422, { error: { code: "validation_failed", message: "Some of the details need fixing.", fields: { email: "Enter one email address, like hello@example.com.", "social.linkedin": "Enter the full https:// address of your LinkedIn page." } } });
    const user = userEvent.setup();
    render(<CompanyForm initial={emptyCompany} />);
    await user.type(screen.getByLabelText("Contact email"), "nope");
    await user.type(screen.getByLabelText("LinkedIn"), "javascript:alert(1)");
    await user.click(screen.getByRole("button", { name: "Save company details" }));
    expect(await screen.findByText("Enter one email address, like hello@example.com.")).toBeTruthy();
    expect(screen.getAllByRole("alert").some((a) => /full https:\/\/ address of your LinkedIn/.test(a.textContent ?? ""))).toBe(true);
    expect(screen.getByLabelText("Contact email").getAttribute("aria-invalid")).toBe("true");
    expect(screen.getByLabelText("GitHub").getAttribute("aria-invalid")).toBe("false");
    expect((screen.getByLabelText("Contact email") as HTMLInputElement).value).toBe("nope");
    expect(screen.getAllByRole("alert").length).toBeGreaterThanOrEqual(2);
  });
  it("says so when the server cannot be reached, and can be tried again", async () => {
    fetchMock.mockRejectedValue(new Error("offline"));
    const user = userEvent.setup();
    render(<CompanyForm initial={emptyCompany} />);
    await user.click(screen.getByRole("button", { name: "Save company details" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/Could not reach the server/);
    expect((screen.getByRole("button", { name: "Save company details" }) as HTMLButtonElement).disabled).toBe(false);
  });
  it("sends an expired session back to sign in", async () => {
    reply(401, {});
    const loc = { href: "" }; vi.stubGlobal("location", loc);
    const user = userEvent.setup();
    render(<CompanyForm initial={emptyCompany} />);
    await user.click(screen.getByRole("button", { name: "Save company details" }));
    await waitFor(() => expect(loc.href).toBe("/admin/login?expired=1"));
  });
});

describe("notification recipients form", () => {
  it("sends the list as entered and shows what the server saved (lower-cased, de-duplicated)", async () => {
    reply(200, { data: { recipients: ["sales@example.com", "ops@example.com"], fallback: [], source: "saved" } });
    const user = userEvent.setup();
    render(<NotificationsForm initial={{ recipients: [], fallback: ["env@example.com"], source: "deployment" }} />);
    expect(screen.getByText(/env@example.com/)).toBeTruthy();
    await user.type(screen.getByLabelText("Who receives internal notifications"), "Sales@Example.com, sales@example.com\nops@example.com");
    await user.click(screen.getByRole("button", { name: "Save recipients" }));
    await screen.findByText("Saved.");
    expect(fetchMock.mock.calls[0][0]).toBe("/api/admin/settings/notifications");
    expect(JSON.parse(fetchMock.mock.calls[0][1].body).recipients).toEqual(["Sales@Example.com", "sales@example.com", "ops@example.com"]);
    expect((screen.getByLabelText("Who receives internal notifications") as HTMLTextAreaElement).value).toBe("sales@example.com\nops@example.com");
    expect(screen.getByText("Internal notifications go to the list above.")).toBeTruthy();
  });
  it("shows the server's reason when the list is refused", async () => {
    reply(422, { error: { code: "validation_failed", fields: { recipients: "Use at most 5 recipients." } } });
    const user = userEvent.setup();
    render(<NotificationsForm initial={{ recipients: [], fallback: [], source: "none" }} />);
    expect(screen.getByText(/No one is set to receive/)).toBeTruthy();
    await user.type(screen.getByLabelText("Who receives internal notifications"), "a@x.com");
    await user.click(screen.getByRole("button", { name: "Save recipients" }));
    expect(await screen.findByText("Use at most 5 recipients.")).toBeTruthy();
    expect(screen.getByLabelText("Who receives internal notifications").getAttribute("aria-invalid")).toBe("true");
  });
});
