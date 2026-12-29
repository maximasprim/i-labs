import { describe, expect, it } from "vitest";
import { mergeCompany, socialLinks, type Company } from "./company";

const env: Company = { email: "env@example.com", phone: "+1 000", address: undefined, social: { LinkedIn: "https://linkedin.com/company/env", GitHub: undefined, X: undefined } };
const saved = { email: "hello@example.com", phone: "+254 700 000000", address: "1 Example Road", social: { linkedin: "https://www.linkedin.com/company/saved", github: "https://github.com/saved", x: "" } };

describe("company details", () => {
  it("use what staff saved, field by field, over the deployment settings", () => {
    const c = mergeCompany(env, saved);
    expect(c).toEqual({ email: "hello@example.com", phone: "+254 700 000000", address: "1 Example Road", social: { LinkedIn: "https://www.linkedin.com/company/saved", GitHub: "https://github.com/saved", X: undefined } });
  });
  it("fall back to the deployment setting for anything staff left empty", () => {
    const c = mergeCompany(env, { email: "", phone: "  ", address: "", social: { linkedin: "", github: "", x: "" } });
    expect(c).toEqual(env);
  });
  it("use the deployment settings alone when nothing is saved or the API is unavailable", () => {
    for (const s of [undefined, null, "oops" as never, 42 as never]) expect(mergeCompany(env, s)).toEqual(env);
    expect(mergeCompany(env, {})).toEqual(env);
  });
  it("invent nothing: with no settings anywhere, nothing is shown", () => {
    const none: Company = { social: {} };
    const c = mergeCompany(none, { email: "", phone: "", address: "", social: {} });
    expect(c.email ?? c.phone ?? c.address).toBeUndefined();
    expect(socialLinks(c)).toEqual([]);
  });
  it("never turn a harmful value into a link, even if one reaches the page from the API", () => {
    const c = mergeCompany(env, {
      email: "x@y.com\nBcc: evil@z.com", social: { linkedin: "javascript:alert(1)", github: "http://github.com/x", x: "data:text/html,x" },
    });
    expect(c.email).toBe("env@example.com");
    expect(c.social.LinkedIn).toBe("https://linkedin.com/company/env"); // the safe fallback, not the script link
    expect(c.social.GitHub).toBeUndefined();
    expect(c.social.X).toBeUndefined();
    expect(JSON.stringify(c)).not.toContain("javascript:");
  });
  it("reject an email that is not a single plain address", () => {
    for (const bad of ["not an email", "a@b", "<a@b.com>", "a@b.com, c@d.com", "\"x\"@b.com", "a b@c.com"]) expect(mergeCompany({ social: {} }, { email: bad }).email, bad).toBeUndefined();
  });
  it("limit the length of everything", () => {
    const c = mergeCompany({ social: {} }, { phone: "9".repeat(100), address: "a".repeat(1000) });
    expect(c.phone).toHaveLength(40);
    expect(c.address).toHaveLength(300);
  });
});
