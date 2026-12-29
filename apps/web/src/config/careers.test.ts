import { describe, expect, it } from "vitest";
import { parseRoles, readCareers } from "./careers";

describe("careers settings", () => {
  it("is off by default and for anything but the word true", () => {
    expect(readCareers({}).enabled).toBe(false);
    for (const v of ["", "1", "yes", "false", "TRUEISH"]) expect(readCareers({ NEXT_PUBLIC_CAREERS_ENABLED: v }).enabled, v).toBe(false);
    expect(readCareers({ NEXT_PUBLIC_CAREERS_ENABLED: " True " }).enabled).toBe(true);
  });
  it("uses the careers email, else the contact email, else none", () => {
    expect(readCareers({ NEXT_PUBLIC_CAREERS_EMAIL: "jobs@x.test", NEXT_PUBLIC_CONTACT_EMAIL: "hi@x.test" }).email).toBe("jobs@x.test");
    expect(readCareers({ NEXT_PUBLIC_CONTACT_EMAIL: "hi@x.test" }).email).toBe("hi@x.test");
    expect(readCareers({}).email).toBeUndefined();
  });
  it("ignores malformed role settings instead of throwing", () => {
    for (const raw of [undefined, "", "not json", "{}", "42", "null", '"x"']) expect(parseRoles(raw), String(raw)).toEqual([]);
  });
  it("keeps valid roles and drops entries without a title", () => {
    const roles = parseRoles(JSON.stringify([{ title: " Engineer ", location: "Remote" }, { location: "Nowhere" }, null, 7, { title: "   " }]));
    expect(roles).toEqual([{ title: "Engineer", location: "Remote", type: undefined, summary: undefined, applyUrl: undefined }]);
  });
  it("accepts only https apply links", () => {
    const apply = (u: string) => parseRoles(JSON.stringify([{ title: "T", applyUrl: u }]))[0].applyUrl;
    expect(apply("https://jobs.example.com/1")).toBe("https://jobs.example.com/1");
    for (const bad of ["javascript:alert(1)", "http://jobs.example.com", "data:text/html,x", "//evil.test", "not a url", "mailto:a@b.test"]) expect(apply(bad), bad).toBeUndefined();
  });
  it("caps lengths and the number of roles", () => {
    const many = Array.from({ length: 80 }, (_, i) => ({ title: `Role ${i}` }));
    expect(parseRoles(JSON.stringify(many))).toHaveLength(50);
    expect(parseRoles(JSON.stringify([{ title: "x".repeat(500) }]))[0].title).toHaveLength(120);
  });
});
