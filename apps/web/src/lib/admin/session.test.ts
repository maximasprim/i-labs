import { describe, expect, it } from "vitest";
import { cookieOptions, jwtExp, safeNext, sameOrigin } from "./session";

const b64 = (o: object) => Buffer.from(JSON.stringify(o)).toString("base64url");
const token = (payload: object) => `${b64({ alg: "HS256" })}.${b64(payload)}.sig`;

describe("jwtExp", () => {
  it("reads exp from a token", () => expect(jwtExp(token({ exp: 1900000000 }))).toBe(1900000000));
  it("returns null for missing, malformed or exp-less tokens", () => {
    expect(jwtExp(undefined)).toBeNull();
    expect(jwtExp("garbage")).toBeNull();
    expect(jwtExp("a.%%%.c")).toBeNull();
    expect(jwtExp(token({ sub: "x" }))).toBeNull();
  });
});

describe("safeNext (open redirect protection)", () => {
  it("allows admin paths", () => {
    expect(safeNext("/admin")).toBe("/admin");
    expect(safeNext("/admin/leads?status=new")).toBe("/admin/leads?status=new");
  });
  it.each(["https://evil.com", "//evil.com", "/\\evil.com", "/adminx", "/admin/../etc", "/admin\\..\\x", "/admin/login", "", "javascript:alert(1)"])("rejects %s", (v) => {
    expect(safeNext(v)).toBe("/admin");
  });
  it("handles null and undefined", () => {
    expect(safeNext(null)).toBe("/admin");
    expect(safeNext(undefined)).toBe("/admin");
  });
});

describe("sameOrigin", () => {
  const req = (h: Record<string, string>) => new Request("http://site.test/x", { method: "POST", headers: h });
  it("accepts matching origin and requests without Origin", () => {
    expect(sameOrigin(req({ origin: "http://site.test", host: "site.test" }))).toBe(true);
    expect(sameOrigin(req({ host: "site.test" }))).toBe(true);
  });
  it("rejects other or malformed origins", () => {
    expect(sameOrigin(req({ origin: "http://evil.test", host: "site.test" }))).toBe(false);
    expect(sameOrigin(req({ origin: "not a url", host: "site.test" }))).toBe(false);
    expect(sameOrigin(req({ origin: "http://site.test.evil.test", host: "site.test" }))).toBe(false);
  });
});

describe("cookieOptions", () => {
  it("is httpOnly and SameSite=strict, never negative", () => {
    const o = cookieOptions(-5);
    expect(o).toMatchObject({ httpOnly: true, sameSite: "strict", path: "/", maxAge: 0 });
  });
});
