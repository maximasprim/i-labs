import { describe, expect, it } from "vitest";
import { inquirySchema } from "./inquirySchema";

const valid = { fullName: "Amina Otieno", email: "amina@example.com", description: "We need a customer portal for our SME.", consent: true };

describe("inquirySchema", () => {
  it("accepts a valid inquiry", () => {
    expect(inquirySchema.safeParse(valid).success).toBe(true);
  });
  it("rejects missing consent and bad email", () => {
    const r = inquirySchema.safeParse({ ...valid, consent: false, email: "nope" });
    expect(r.success).toBe(false);
  });
  it("rejects filled honeypot", () => {
    expect(inquirySchema.safeParse({ ...valid, website: "x" }).success).toBe(false);
  });
  it("defaults to no attachments", () => {
    const r = inquirySchema.safeParse(valid);
    expect(r.success && r.data.attachmentIds).toEqual([]);
  });
  it("accepts ids of uploaded files", () => {
    const id = "11111111-1111-4111-8111-111111111111";
    const r = inquirySchema.safeParse({ ...valid, attachmentIds: [id] });
    expect(r.success && r.data.attachmentIds).toEqual([id]);
  });
  it.each([["not ids", ["../../etc/passwd"]], ["an empty string", [""]], ["a string instead of a list", "11111111-1111-4111-8111-111111111111"], ["more than ten", Array(11).fill("11111111-1111-4111-8111-111111111111")]])("rejects %s", (_n, v) => {
    expect(inquirySchema.safeParse({ ...valid, attachmentIds: v }).success).toBe(false);
  });
});
