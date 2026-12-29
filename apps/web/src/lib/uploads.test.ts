import { describe, expect, it } from "vitest";
import { checkFile, extensionOf, formatBytes, parseUploadConfig, uploadErrorMessage, type UploadConfig } from "./uploads";

const good = { data: { enabled: true, maxBytes: 4194304, maxFiles: 3, accept: [".pdf", ".png", ".jpg,.jpeg", ".txt", ".docx", ".xlsx"], pendingHours: 24 } };
const cfg = parseUploadConfig(good) as UploadConfig;

describe("parseUploadConfig", () => {
  it("reads the settings the API reports and splits grouped extensions", () => {
    expect(cfg).toEqual({ enabled: true, maxBytes: 4194304, maxFiles: 3, accept: [".pdf", ".png", ".jpg", ".jpeg", ".txt", ".docx", ".xlsx"], pendingHours: 24 });
  });
  it.each([
    ["switched off", { data: { enabled: false } }],
    ["switched off but still listing valid limits", { data: { ...good.data, enabled: false } }],
    ["enabled given as the text \"true\"", { data: { ...good.data, enabled: "true" } }],
    ["no data", {}], ["null", null], ["a string", "on"],
    ["enabled but no limits", { data: { enabled: true } }],
    ["a negative size", { data: { ...good.data, maxBytes: -1 } }],
    ["a size over 64 MB", { data: { ...good.data, maxBytes: 65 << 20 } }],
    ["a fractional file count", { data: { ...good.data, maxFiles: 2.5 } }],
    ["more than 10 files", { data: { ...good.data, maxFiles: 11 } }],
    ["no extensions", { data: { ...good.data, accept: [] } }],
    ["only nonsense extensions", { data: { ...good.data, accept: ["pdf", "../x", "<b>"] } }],
    ["extensions not a list", { data: { ...good.data, accept: ".pdf" } }],
    ["numbers as strings", { data: { ...good.data, maxFiles: "3" } }],
  ])("treats %s as attachments off", (_n, json) => expect(parseUploadConfig(json)).toBeNull());
});

describe("checkFile", () => {
  it("accepts a normal file", () => expect(checkFile({ name: "Brief.PDF", size: 1000 }, cfg)).toBeNull());
  it("explains an empty file, a large file and a wrong type", () => {
    expect(checkFile({ name: "a.pdf", size: 0 }, cfg)).toMatch(/empty/);
    expect(checkFile({ name: "a.pdf", size: 4 * 1024 * 1024 + 1 }, cfg)).toBe("That file is larger than 4 MB.");
    expect(checkFile({ name: "a.exe", size: 10 }, cfg)).toMatch(/cannot be attached/);
    expect(checkFile({ name: "noextension", size: 10 }, cfg)).toMatch(/cannot be attached/);
    expect(checkFile({ name: "a.pdf.exe", size: 10 }, cfg)).toMatch(/cannot be attached/);
  });
  it("accepts a file exactly at the limit", () => expect(checkFile({ name: "a.png", size: cfg.maxBytes }, cfg)).toBeNull());
});

describe("small helpers", () => {
  it("formats sizes for people", () => {
    expect(formatBytes(10)).toBe("10 bytes");
    expect(formatBytes(1500)).toBe("1 KB");
    expect(formatBytes(1536)).toBe("2 KB");
    expect(formatBytes(1)).toBe("1 byte");
    expect(formatBytes(4 * 1024 * 1024)).toBe("4 MB");
    expect(formatBytes(2.5 * 1024 * 1024)).toBe("2.5 MB");
    expect(formatBytes(15 * 1024 * 1024)).toBe("15 MB");
  });
  it("finds the extension", () => {
    expect(extensionOf("a.PDF")).toBe(".pdf");
    expect(extensionOf("archive.tar.gz")).toBe(".gz");
    expect(extensionOf(".hidden")).toBe("");
    expect(extensionOf("none")).toBe("");
  });
});

describe("uploadErrorMessage", () => {
  it("shows the API's own plain message for the expected failures", () => {
    expect(uploadErrorMessage(422, { error: { message: "That file's content does not match a PDF." } })).toBe("That file's content does not match a PDF.");
    expect(uploadErrorMessage(413, { error: { message: "That file is larger than 4 MB." } })).toBe("That file is larger than 4 MB.");
  });
  it("never shows anything technical for other failures", () => {
    for (const s of [500, 502, 400]) {
      expect(uploadErrorMessage(s, { error: { message: "pq: connection refused at db.internal:5432" } })).toBe("We could not attach that file. Please try again, or send your inquiry without it.");
    }
    expect(uploadErrorMessage(500, null)).toMatch(/could not attach/);
    expect(uploadErrorMessage(422, { error: { message: "x".repeat(500) } })).toMatch(/could not attach/);
  });
  it("tells a visitor who is going too fast to wait", () => expect(uploadErrorMessage(429, {})).toMatch(/wait a minute/));
});
