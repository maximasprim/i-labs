import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

const { refresh } = vi.hoisted(() => ({ refresh: vi.fn() }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh, push: vi.fn() }) }));

import { ConsultationBooker } from "./ConsultationBooker";
import { ConsultLink } from "./ConsultLink";
import { ConsultationActions } from "./admin/ConsultationActions";
import { AvailabilityForm } from "./admin/AvailabilityForm";
import type { AvailabilityConfig } from "@/lib/admin/availability";

const fetchMock = vi.fn();
beforeEach(() => { fetchMock.mockReset(); refresh.mockClear(); vi.stubGlobal("fetch", fetchMock); });
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });
const res = (status: number, body: unknown) => ({ ok: status < 400, status, json: async () => body });
const SLOTS = ["2026-10-19T06:00:00Z", "2026-10-19T06:30:00Z", "2026-10-20T06:00:00Z"];

function route(over: Record<string, () => unknown> = {}) {
  fetchMock.mockImplementation(async (url: string) => {
    for (const [k, fn] of Object.entries(over)) if (String(url).includes(k)) return fn();
    if (String(url).includes("/config")) return res(200, { data: { enabled: true, businessTimezone: "Africa/Nairobi", slotMinutes: 30 } });
    if (String(url).includes("/slots")) return res(200, { data: { slots: SLOTS } });
    return res(404, {});
  });
}

describe("ConsultationBooker", () => {
  it("shows a clear closed state and loads no times when booking is off", async () => {
    route({ "/config": () => res(200, { data: { enabled: false } }) });
    render(<ConsultationBooker />);
    await screen.findByText("Consultation booking is not open yet");
    expect(screen.getByRole("link", { name: "Start a project" }).getAttribute("href")).toBe("/start-a-project");
    expect(fetchMock.mock.calls.some((c) => String(c[0]).includes("/slots"))).toBe(false);
  });

  it("shows times in the chosen time zone and books the exact moment", async () => {
    route({ "/api/consultations": () => res(201, { data: { reference: "PC-261012-ABCD1234", startsAt: "2026-10-19T06:00:00Z" } }) });
    // the generic booking URL also matches /config and /slots, so route the POST explicitly
    fetchMock.mockImplementation(async (url: string, init?: { method?: string }) => {
      if (init?.method === "POST") return res(201, { data: { reference: "PC-261012-ABCD1234", startsAt: "2026-10-19T06:00:00Z" } });
      if (String(url).includes("/config")) return res(200, { data: { enabled: true, businessTimezone: "Africa/Nairobi", slotMinutes: 30 } });
      return res(200, { data: { slots: SLOTS } });
    });
    const user = userEvent.setup();
    render(<ConsultationBooker />);
    await screen.findByRole("tablist", { name: "Days" });
    await user.selectOptions(screen.getByLabelText("Your time zone"), "Africa/Nairobi");
    expect(screen.getByRole("tab", { name: "Mon 19 Oct" })).toBeTruthy();
    expect(screen.getByRole("tab", { name: "Tue 20 Oct" })).toBeTruthy();
    const group = screen.getByRole("radiogroup", { name: /Times on Mon 19 Oct/ });
    expect(within(group).getAllByRole("radio").map((r) => r.textContent)).toEqual(["09:00", "09:30"]);
    await user.selectOptions(screen.getByLabelText("Your time zone"), "America/Los_Angeles");
    expect(screen.getByRole("tab", { name: "Sun 18 Oct" })).toBeTruthy(); // 23:00 the day before for this visitor
    await user.selectOptions(screen.getByLabelText("Your time zone"), "Africa/Nairobi");

    expect(screen.queryByLabelText("Full name")).toBeNull();
    await user.click(screen.getByRole("radio", { name: "09:00" }));
    expect(screen.getByText(/Selected: Monday 19 October 2026, 09:00 \(Africa\/Nairobi\)/)).toBeTruthy();
    await user.type(screen.getByLabelText("Full name"), "Amina Otieno");
    await user.type(screen.getByLabelText("Email"), "amina@example.com");
    await user.click(screen.getByRole("checkbox", { name: /I agree/ }));
    await user.click(screen.getByRole("button", { name: "Request this time" }));
    await screen.findByText("Consultation requested");
    expect(screen.getByText("PC-261012-ABCD1234")).toBeTruthy();
    const post = fetchMock.mock.calls.find((c) => c[1]?.method === "POST")!;
    expect(JSON.parse(post[1].body)).toEqual({ fullName: "Amina Otieno", email: "amina@example.com", topic: "", startsAt: "2026-10-19T06:00:00Z", timezone: "Africa/Nairobi", consent: true, website: "" });
  });

  it("explains a time that was just taken, clears the choice and reloads the times", async () => {
    let slotCalls = 0;
    fetchMock.mockImplementation(async (url: string, init?: { method?: string }) => {
      if (init?.method === "POST") return res(409, { error: { code: "slot_unavailable", message: "Sorry, that time was just taken. Please choose another.", fields: { startsAt: "That time is no longer available." } } });
      if (String(url).includes("/config")) return res(200, { data: { enabled: true, businessTimezone: "Africa/Nairobi" } });
      slotCalls++;
      return res(200, { data: { slots: slotCalls === 1 ? SLOTS : SLOTS.slice(1) } });
    });
    const user = userEvent.setup();
    render(<ConsultationBooker />);
    await screen.findByRole("tablist");
    await user.selectOptions(screen.getByLabelText("Your time zone"), "Africa/Nairobi");
    await user.click(screen.getByRole("radio", { name: "09:00" }));
    await user.type(screen.getByLabelText("Full name"), "Amina Otieno");
    await user.type(screen.getByLabelText("Email"), "amina@example.com");
    await user.click(screen.getByRole("checkbox", { name: /I agree/ }));
    await user.click(screen.getByRole("button", { name: "Request this time" }));
    await waitFor(() => expect(slotCalls).toBe(2));
    expect(await screen.findAllByText(/just taken/)).not.toHaveLength(0);
    expect(screen.queryByLabelText("Full name")).toBeNull();
  });

  it("shows server field errors next to the fields", async () => {
    fetchMock.mockImplementation(async (url: string, init?: { method?: string }) => {
      if (init?.method === "POST") return res(422, { error: { message: "Some fields need attention.", fields: { email: "Enter a valid email address.", consent: "Please agree to the privacy notice so we can respond." } } });
      if (String(url).includes("/config")) return res(200, { data: { enabled: true, businessTimezone: "Africa/Nairobi" } });
      return res(200, { data: { slots: SLOTS } });
    });
    const user = userEvent.setup();
    render(<ConsultationBooker />);
    await screen.findByRole("tablist");
    await user.click((await screen.findAllByRole("radio"))[0]);
    await user.type(screen.getByLabelText("Full name"), "Amina Otieno");
    await user.click(screen.getByRole("button", { name: "Request this time" }));
    expect(await screen.findByText("Enter a valid email address.")).toBeTruthy();
    expect(screen.getByLabelText("Email").getAttribute("aria-invalid")).toBe("true");
    expect((screen.getByLabelText("Full name") as HTMLInputElement).value).toBe("Amina Otieno");
  });

  it("says so when there are no free times, and offers a way forward", async () => {
    route({ "/slots": () => res(200, { data: { slots: [] } }) });
    render(<ConsultationBooker />);
    await screen.findByText(/no free times in the next two weeks/);
    expect(screen.getByRole("link", { name: /send us a project inquiry/ })).toBeTruthy();
  });

  it("offers a retry when the times cannot be loaded", async () => {
    let n = 0;
    route({ "/slots": () => { n++; return n === 1 ? res(503, {}) : res(200, { data: { slots: SLOTS } }); } });
    const user = userEvent.setup();
    render(<ConsultationBooker />);
    await screen.findByText(/could not load the available times/);
    await user.click(screen.getByRole("button", { name: "Try again" }));
    await screen.findByRole("tablist");
  });
});

describe("ConsultLink", () => {
  it("appears only while booking is open", async () => {
    fetchMock.mockResolvedValue(res(200, { data: { enabled: true } }));
    const { unmount } = render(<ConsultLink>Book a consultation</ConsultLink>);
    expect((await screen.findByRole("link", { name: "Book a consultation" })).getAttribute("href")).toBe("/book-a-consultation");
    unmount();
    fetchMock.mockResolvedValue(res(200, { data: { enabled: false } }));
    const off = render(<ConsultLink>Book a consultation</ConsultLink>);
    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2));
    expect(off.container.firstChild).toBeNull();
  });
  it("stays hidden when the status cannot be read", async () => {
    fetchMock.mockRejectedValue(new Error("offline"));
    const { container } = render(<ConsultLink>Book</ConsultLink>);
    await waitFor(() => expect(fetchMock).toHaveBeenCalled());
    expect(container.firstChild).toBeNull();
  });
});

describe("ConsultationActions", () => {
  it("confirms with an optional https meeting link, then refreshes", async () => {
    fetchMock.mockResolvedValue(res(200, { data: {} }));
    const user = userEvent.setup();
    render(<ConsultationActions id="C1" status="requested" />);
    await user.click(screen.getByRole("button", { name: "Confirm" }));
    await user.type(screen.getByLabelText(/Meeting link/), "https://meet.example.com/abc");
    await user.click(screen.getByRole("button", { name: "Confirm and email the visitor" }));
    await waitFor(() => expect(refresh).toHaveBeenCalled());
    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe("/api/admin/consultations/C1");
    expect(init.method).toBe("PATCH");
    expect(init.headers["X-Requested-With"]).toBe("pm-admin");
    expect(JSON.parse(init.body)).toEqual({ status: "confirmed", meetingUrl: "https://meet.example.com/abc" });
  });
  it("tells staff the note stays internal when cancelling", async () => {
    fetchMock.mockResolvedValue(res(200, { data: {} }));
    const user = userEvent.setup();
    render(<ConsultationActions id="C1" status="requested" />);
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.getByText(/never sent to the visitor/)).toBeTruthy();
    await user.type(screen.getByLabelText(/Internal note/), "Team unavailable");
    await user.click(screen.getByRole("button", { name: "Cancel and email the visitor" }));
    await waitFor(() => expect(refresh).toHaveBeenCalled());
    expect(JSON.parse(fetchMock.mock.calls[0][1].body)).toEqual({ status: "cancelled", note: "Team unavailable" });
  });
  it("lets a confirmed consultation be completed, and offers no actions once it is final", async () => {
    fetchMock.mockResolvedValue(res(200, { data: {} }));
    const user = userEvent.setup();
    const { unmount } = render(<ConsultationActions id="C1" status="confirmed" />);
    expect(screen.queryByRole("button", { name: "Confirm" })).toBeNull();
    await user.click(screen.getByRole("button", { name: "Mark completed" }));
    await waitFor(() => expect(JSON.parse(fetchMock.mock.calls[0][1].body)).toEqual({ status: "completed" }));
    unmount();
    for (const s of ["completed", "cancelled"]) { render(<ConsultationActions id="C1" status={s} />); expect(screen.getByText("No actions")).toBeTruthy(); cleanup(); }
  });
  it("shows the server's reason when a change is refused", async () => {
    fetchMock.mockResolvedValue(res(422, { error: { message: "Some fields need attention.", fields: { meetingUrl: "Enter a full link starting with https://" } } }));
    const user = userEvent.setup();
    render(<ConsultationActions id="C1" status="requested" />);
    await user.click(screen.getByRole("button", { name: "Confirm" }));
    await user.type(screen.getByLabelText(/Meeting link/), "http://nope");
    await user.click(screen.getByRole("button", { name: "Confirm and email the visitor" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/starting with https/));
    expect(refresh).not.toHaveBeenCalled();
  });
});

describe("AvailabilityForm", () => {
  const initial: AvailabilityConfig = { enabled: false, timezone: "Africa/Nairobi", slotMinutes: 30, minNoticeHours: 24, maxDaysAhead: 30, maxPerDay: 6, blackoutDates: [], weekly: { mon: [{ start: "09:00", end: "17:00" }] } };

  it("starts switched off and shows the weekly hours as editable text", () => {
    render(<AvailabilityForm initial={initial} />);
    expect((screen.getByRole("checkbox", { name: /Let visitors book consultations/ }) as HTMLInputElement).checked).toBe(false);
    expect((screen.getByLabelText("Monday") as HTMLInputElement).value).toBe("09:00-17:00");
    expect((screen.getByLabelText("Saturday") as HTMLInputElement).value).toBe("");
  });
  it("saves the edited settings in the format the API expects", async () => {
    fetchMock.mockResolvedValue(res(200, { data: {} }));
    const user = userEvent.setup();
    render(<AvailabilityForm initial={initial} />);
    await user.click(screen.getByRole("checkbox", { name: /Let visitors book consultations/ }));
    const tue = screen.getByLabelText("Tuesday");
    await user.type(tue, "9:00-12:30, 14:00-17:00");
    await user.type(screen.getByLabelText(/Days off/), "2026-12-25");
    await user.click(screen.getByRole("button", { name: "Save availability" }));
    await waitFor(() => expect(screen.getByRole("status").textContent).toMatch(/Visitors can now book/));
    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe("/api/admin/consultations/availability");
    expect(init.method).toBe("PUT");
    expect(init.headers["X-Requested-With"]).toBe("pm-admin");
    const body = JSON.parse(init.body);
    expect(body.enabled).toBe(true);
    expect(body.weekly.tue).toEqual([{ start: "09:00", end: "12:30" }, { start: "14:00", end: "17:00" }]);
    expect(body.weekly.sat).toBeUndefined();
    expect(body.blackoutDates).toEqual(["2026-12-25"]);
    expect(body.slotMinutes).toBe(30);
  });
  it("points at the day with a typo and sends nothing", async () => {
    const user = userEvent.setup();
    render(<AvailabilityForm initial={initial} />);
    await user.type(screen.getByLabelText("Wednesday"), "nine to five");
    await user.click(screen.getByRole("button", { name: "Save availability" }));
    expect(screen.getByRole("alert").textContent).toMatch(/^Wednesday:/);
    expect(fetchMock).not.toHaveBeenCalled();
  });
  it("shows the server's explanation when settings are refused", async () => {
    fetchMock.mockResolvedValue(res(422, { error: { message: "\"Mars/Base\" is not a known time zone" } }));
    const user = userEvent.setup();
    render(<AvailabilityForm initial={initial} />);
    await user.click(screen.getByRole("button", { name: "Save availability" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/not a known time zone/));
  });
});
