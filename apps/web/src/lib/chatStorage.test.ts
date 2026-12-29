import { describe, expect, it } from "vitest";
import { chatStorageNote, daysFromStatus } from "./chatStorage";

describe("what the Privacy Policy says about assistant chats", () => {
  it("only claims 'not stored' when it knows they are not", () => {
    expect(chatStorageNote(0)).toMatch(/do not store them in our database/);
    expect(chatStorageNote(null)).not.toMatch(/do not store/);
    expect(chatStorageNote(30)).not.toMatch(/do not store/);
  });
  it("states the retention period, automatic deletion, scrubbing, access and logging when saved", () => {
    const t = chatStorageNote(30);
    expect(t).toMatch(/30 days/);
    expect(t).toMatch(/deleted automatically/);
    expect(t).toMatch(/Email addresses, web links and phone numbers are removed/);
    expect(t).toMatch(/Only authorized/);
    expect(t).toMatch(/logged/);
    expect(t).toMatch(/ask us to delete/);
    expect(chatStorageNote(1)).toMatch(/1 day\b/);
  });
  it("is honest when the setting cannot be determined", () => {
    expect(chatStorageNote(null)).toMatch(/may be saved/);
  });
});

describe("daysFromStatus", () => {
  it("never turns 'could not find out' into 'not stored'", () => {
    expect(daysFromStatus({ status: "unavailable" })).toBeNull();
    expect(daysFromStatus({ status: "notfound" })).toBeNull();
  });
  it("reads the real setting", () => {
    expect(daysFromStatus({ status: "ok", data: { enabled: true, retentionDays: 30 } })).toBe(30);
    expect(daysFromStatus({ status: "ok", data: { enabled: true, retentionDays: 0 } })).toBe(0);
    expect(daysFromStatus({ status: "ok", data: { enabled: true } })).toBe(0); // an older API that has no saving at all
    expect(daysFromStatus({ status: "ok", data: { enabled: false, retentionDays: 30 } })).toBe(0); // no assistant, so no chats
    expect(daysFromStatus({ status: "ok", data: { enabled: true, retentionDays: -3 } })).toBe(0);
    expect(daysFromStatus({ status: "ok", data: { enabled: true, retentionDays: 2.5 } })).toBe(0);
  });
});
