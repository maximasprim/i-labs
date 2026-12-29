import { describe, expect, it } from "vitest";
import { attachmentNote, attachmentState } from "./attachmentNote";

const on = { enabled: true, maxBytes: 4194304, maxFiles: 3, accept: [".pdf"], pendingHours: 24 };

describe("attachmentState", () => {
  it("reads the settings", () => expect(attachmentState({ status: "ok", data: on })).toEqual({ kind: "on", hours: 24 }));
  it("is off when the API says so, or sends nonsense", () => {
    expect(attachmentState({ status: "ok", data: { enabled: false } })).toEqual({ kind: "off" });
    expect(attachmentState({ status: "ok", data: "yes" })).toEqual({ kind: "off" });
  });
  it("is unknown when the API cannot be asked", () => {
    expect(attachmentState({ status: "unavailable" })).toEqual({ kind: "unknown" });
    expect(attachmentState({ status: "notfound" })).toEqual({ kind: "unknown" });
  });
});

describe("what the Privacy Policy says about attached files", () => {
  it("says nothing when attachments are off", () => expect(attachmentNote({ kind: "off" }, "PriMus")).toBeNull());
  it("states the real waiting time, who can open files, that opening is recorded, and how to ask for deletion", () => {
    const t = attachmentNote({ kind: "on", hours: 24 }, "PriMus")!;
    expect(t).toContain("within 24 hours");
    expect(t).toMatch(/Only authorized PriMus personnel can open it/);
    expect(t).toMatch(/each time one is opened it is recorded/);
    expect(t).toMatch(/ask us to delete/);
  });
  it("uses the singular for one hour", () => expect(attachmentNote({ kind: "on", hours: 1 }, "X")).toContain("within 1 hour,"));
  it("does not invent a number when it could not find out, and leaves the backup period for the company to fill in", () => {
    const t = attachmentNote({ kind: "unknown" }, "PriMus")!;
    expect(t).not.toMatch(/\b\d+ hours?\b/);
    expect(t).toContain("[backup period to be set by the company]");
  });
  it("never claims scanning, encryption, certification or a retention period it does not provide", () => {
    for (const state of [{ kind: "on" as const, hours: 24 }, { kind: "unknown" as const }]) {
      expect(attachmentNote(state, "PriMus")).not.toMatch(/virus|malware|scan|encrypt|certif|compliant|iso|secure/i);
    }
  });
});
