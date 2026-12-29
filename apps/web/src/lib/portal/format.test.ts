import { describe, expect, it } from "vitest";
import { formatDate, formatWhen, milestoneStatusLabel, progress, projectStatusLabel, staffMilestoneLabel, tone } from "./format";

describe("portal formatting", () => {
  it("shows a date-only value as that date, whatever the viewer's time zone", () => {
    expect(formatDate("2026-03-31")).toBe("31 Mar 2026");
    expect(formatDate("2026-01-01")).toBe("1 Jan 2026");
    expect(formatDate("2026-03-31T23:59:59Z")).toBe("31 Mar 2026"); // only the date part is used
  });
  it("shows nothing for a missing or malformed date, never 'Invalid Date'", () => {
    for (const v of [null, undefined, "", "tomorrow", "31/03/2026"]) expect(formatDate(v), String(v)).toBe("");
    for (const v of [null, undefined, "", "not a time"]) expect(formatWhen(v), String(v)).toBe("");
  });
  it("formats a timestamp", () => { expect(formatWhen("2026-03-05T10:00:00Z")).toMatch(/5 Mar 2026/); });
  it("computes progress safely", () => {
    expect(progress(2, 4)).toBe(50);
    expect(progress(0, 0)).toBe(0);
    expect(progress(5, 4)).toBe(100);
    expect(progress(-1, 4)).toBe(0);
    expect(progress(1, 3)).toBe(33);
  });
  it("says things in words and addresses the client directly", () => {
    expect(milestoneStatusLabel.awaiting_approval).toBe("Waiting for your approval");
    expect(staffMilestoneLabel.awaiting_approval).toBe("Awaiting client approval");
    expect(projectStatusLabel.active).toBe("In progress");
  });
  it("uses colour only as a hint", () => {
    expect(tone("approved")).toBe("good"); expect(tone("completed")).toBe("good"); expect(tone("awaiting_approval")).toBe("attention");
    expect(tone("cancelled")).toBe("bad"); expect(tone("upcoming")).toBe("neutral");
  });
});
