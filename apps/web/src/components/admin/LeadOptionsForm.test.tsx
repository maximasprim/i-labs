import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { LeadOptionsForm } from "./SettingsForms";

const defaults = { budgetRanges: ["Under $5,000", "$5,000 to $15,000"], timelines: ["As soon as possible", "Flexible"] };
const initial = { ...defaults, isDefault: true, defaults };
const fetchMock = vi.fn();
const reply = (status: number, body: unknown) => fetchMock.mockResolvedValue({ ok: status >= 200 && status < 300, status, json: async () => body });
beforeEach(() => { fetchMock.mockReset(); vi.stubGlobal("fetch", fetchMock); });
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

describe("budget ranges and timelines form", () => {
  it("starts from the current choices, one per line", () => {
    render(<LeadOptionsForm initial={initial} />);
    expect((screen.getByLabelText("Budget ranges") as HTMLTextAreaElement).value).toBe("Under $5,000\n$5,000 to $15,000");
    expect((screen.getByLabelText("Timelines") as HTMLTextAreaElement).value).toBe("As soon as possible\nFlexible");
    expect(screen.getByText(/never a quote/)).toBeTruthy();
  });
  it("sends each line as a choice, keeping commas, and says how many leads were rescored and which choices need points", async () => {
    reply(200, { data: { ...initial, budgetRanges: ["KES 500,000 and above"], timelines: ["This quarter"], isDefault: false, rescored: 7, unscored: ["KES 500,000 and above", "This quarter"] } });
    const user = userEvent.setup();
    render(<LeadOptionsForm initial={initial} />);
    await user.clear(screen.getByLabelText("Budget ranges"));
    await user.type(screen.getByLabelText("Budget ranges"), "KES 500,000 and above");
    await user.clear(screen.getByLabelText("Timelines"));
    await user.type(screen.getByLabelText("Timelines"), "This quarter");
    await user.click(screen.getByRole("button", { name: "Save choices" }));
    const status = await screen.findByRole("status");
    expect(status.textContent).toContain("7 leads were rescored");
    expect(status.textContent).toContain("KES 500,000 and above, This quarter");
    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe("/api/admin/settings/lead-options");
    expect(init.method).toBe("PUT");
    expect(init.headers["X-Requested-With"]).toBe("pm-admin");
    expect(JSON.parse(init.body)).toEqual({ budgetRanges: ["KES 500,000 and above"], timelines: ["This quarter"] });
  });
  it("shows the server's reason beside the list that is wrong, and keeps what was typed", async () => {
    reply(422, { error: { code: "validation_failed", message: "Some of the choices need fixing.", fields: { budgetRanges: "Choices cannot contain semicolons, angle brackets, quotes or line breaks." } } });
    const user = userEvent.setup();
    render(<LeadOptionsForm initial={initial} />);
    await user.clear(screen.getByLabelText("Budget ranges"));
    await user.type(screen.getByLabelText("Budget ranges"), "a; b");
    await user.click(screen.getByRole("button", { name: "Save choices" }));
    expect((await screen.findAllByRole("alert")).some((a) => /semicolons/.test(a.textContent ?? ""))).toBe(true);
    expect(screen.getByLabelText("Budget ranges").getAttribute("aria-invalid")).toBe("true");
    expect(screen.getByLabelText("Timelines").getAttribute("aria-invalid")).toBe("false");
    expect((screen.getByLabelText("Budget ranges") as HTMLTextAreaElement).value).toBe("a; b");
  });
  it("shows the server's own explanation when a change would stop High priority being reachable", async () => {
    reply(422, { error: { code: "validation_failed", message: "no lead could reach High priority. Adjust the thresholds under Lead scoring first, or keep a higher-scoring choice.", fields: { budgetRanges: "no lead could reach High priority" } } });
    const user = userEvent.setup();
    render(<LeadOptionsForm initial={initial} />);
    await user.click(screen.getByRole("button", { name: "Save choices" }));
    expect((await screen.findAllByRole("alert")).map((a) => a.textContent).join(" ")).toMatch(/Lead scoring/);
  });
  it("can fill the boxes with the original choices without saving anything", async () => {
    const user = userEvent.setup();
    render(<LeadOptionsForm initial={{ ...initial, budgetRanges: ["Custom"], timelines: ["Custom"], isDefault: false }} />);
    await user.click(screen.getByRole("button", { name: "Fill in the original choices" }));
    expect((screen.getByLabelText("Budget ranges") as HTMLTextAreaElement).value).toBe("Under $5,000\n$5,000 to $15,000");
    expect(fetchMock).not.toHaveBeenCalled();
  });
  it("says so when the server cannot be reached", async () => {
    fetchMock.mockRejectedValue(new Error("offline"));
    const user = userEvent.setup();
    render(<LeadOptionsForm initial={initial} />);
    await user.click(screen.getByRole("button", { name: "Save choices" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/Could not reach the server/);
  });
});
