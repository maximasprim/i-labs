import { describe, expect, it } from "vitest";
import { configToForm, formToConfig, parseDates, parseWindows, windowsToText, type AvailabilityConfig } from "./availability";

const cfg: AvailabilityConfig = { enabled: true, timezone: "Africa/Nairobi", slotMinutes: 30, minNoticeHours: 24, maxDaysAhead: 30, maxPerDay: 6, blackoutDates: ["2026-12-25"],
  weekly: { mon: [{ start: "09:00", end: "12:30" }, { start: "14:00", end: "17:00" }], tue: [{ start: "09:00", end: "17:00" }] } };

describe("parseWindows", () => {
  it("parses ranges, tolerating spaces, a single-digit hour, en dashes and 'to'", () => {
    expect(parseWindows("9:00-12:30,  14:00 – 17:00, 18:00 to 19:00")).toEqual({ ok: true, windows: [{ start: "09:00", end: "12:30" }, { start: "14:00", end: "17:00" }, { start: "18:00", end: "19:00" }] });
  });
  it("treats empty text as a day off", () => expect(parseWindows("  ")).toEqual({ ok: true, windows: [] }));
  it.each(["9am-5pm", "09:00", "09:00-", "abc", "09:00-12:30; 14:00-17:00"])("rejects %s with a helpful message", (t) => {
    const r = parseWindows(t);
    expect(r.ok).toBe(false);
    expect(!r.ok && r.error).toMatch(/not a time range like 09:00-12:30/);
  });
});

describe("form conversion", () => {
  it("round-trips a config", () => {
    const back = formToConfig(configToForm(cfg));
    expect(back).toEqual({ ok: true, config: cfg });
  });
  it("shows days off as empty and leaves them out of the settings", () => {
    const f = configToForm(cfg);
    expect(f.days.sat).toBe("");
    const r = formToConfig(f);
    expect(r.ok && Object.keys(r.config.weekly).sort()).toEqual(["mon", "tue"]);
  });
  it("reports which day has a problem", () => {
    const f = configToForm(cfg);
    f.days.wed = "nine to five";
    const r = formToConfig(f);
    expect(r.ok).toBe(false);
    expect(!r.ok && r.field).toBe("day-wed");
    expect(!r.ok && r.error).toMatch(/^Wednesday:/);
  });
  it("splits days off by line or comma", () => expect(parseDates("2026-12-25\n2026-12-26, 2027-01-01")).toEqual(["2026-12-25", "2026-12-26", "2027-01-01"]));
  it("formats windows for editing", () => expect(windowsToText(cfg.weekly.mon)).toBe("09:00-12:30, 14:00-17:00"));
});
