import { describe, expect, it } from "vitest";
import { fullIn, groupSlots, isValidTimeZone, timeIn, timeZones } from "./consult";

describe("time zones", () => {
  it("accepts real zones and rejects nonsense", () => {
    expect(isValidTimeZone("Africa/Nairobi")).toBe(true);
    expect(isValidTimeZone("UTC")).toBe(true);
    for (const bad of ["", "Mars/Base", "x".repeat(65), "Africa/Nairobi; drop table"]) expect(isValidTimeZone(bad)).toBe(false);
  });
  it("offers a list that includes the visitor's own zone", () => {
    const z = timeZones();
    expect(z.length).toBeGreaterThan(5);
    expect(z).toContain("Africa/Nairobi");
  });
});

describe("showing a slot in the visitor's zone", () => {
  it("converts the same moment to different local times", () => {
    expect(timeIn("2026-10-19T06:00:00Z", "Africa/Nairobi")).toBe("09:00");
    expect(timeIn("2026-10-19T06:00:00Z", "Europe/London")).toBe("07:00"); // BST
    expect(timeIn("2026-10-19T06:00:00Z", "Asia/Kolkata")).toBe("11:30");  // half-hour offset
  });
  it("follows daylight saving in the visitor's zone", () => {
    expect(timeIn("2026-03-27T09:00:00Z", "Europe/London")).toBe("09:00"); // GMT
    expect(timeIn("2026-03-30T08:00:00Z", "Europe/London")).toBe("09:00"); // BST, one hour earlier in UTC
  });
  it("words a full date and time", () => expect(fullIn("2026-10-19T06:00:00Z", "Africa/Nairobi")).toBe("Monday 19 October 2026, 09:00"));
});

describe("groupSlots", () => {
  const slots = ["2026-10-20T06:00:00Z", "2026-10-19T06:30:00Z", "2026-10-19T06:00:00Z"];
  it("sorts and groups by the visitor's calendar day", () => {
    const days = groupSlots(slots, "Africa/Nairobi");
    expect(days.map((d) => d.key)).toEqual(["2026-10-19", "2026-10-20"]);
    expect(days[0].slots.map((s) => s.time)).toEqual(["09:00", "09:30"]);
    expect(days[0].label).toBe("Mon 19 Oct");
  });
  it("puts a slot on the previous day for a visitor far west of the business", () => {
    const days = groupSlots(["2026-10-19T06:00:00Z"], "America/Los_Angeles"); // 23:00 the day before in PDT
    expect(days[0].key).toBe("2026-10-18");
    expect(days[0].slots[0].time).toBe("23:00");
  });
  it("handles the end of daylight saving in the visitor's zone", () => {
    const days = groupSlots(["2026-11-02T06:00:00Z"], "America/Los_Angeles"); // PST, UTC-8
    expect(days[0].key).toBe("2026-11-01");
    expect(days[0].slots[0].time).toBe("22:00");
  });
  it("keeps the original UTC instant for booking", () => expect(groupSlots(slots, "Asia/Tokyo")[0].slots[0].iso).toBe("2026-10-19T06:00:00Z"));
  it("is empty for no slots", () => expect(groupSlots([], "UTC")).toEqual([]));
});
