import { describe, expect, it } from "vitest";
import { acceptPath, safePortalNext } from "./session";

describe("where a client goes after signing in", () => {
  it("accepts portal pages, including an invitation with its secret", () => {
    for (const ok of ["/portal", "/portal/projects", "/portal/projects/3f2a-b1", "/portal/accept?token=AbC-_123.xyz~", "/portal/accept?token=a%2Bb"]) expect(safePortalNext(ok), ok).toBe(ok);
  });
  it("sends anything else to the portal home: no open redirects", () => {
    for (const bad of ["https://evil.test", "//evil.test", "/\\evil.test", "/admin", "/admin/leads", "javascript:alert(1)", "/portal/../admin", "/portal//x", "portal", "", null, undefined, "/portalx", "/portal?x=<script>", "/portal/accept?token=a b", "/portal/a\nb"]) {
      expect(safePortalNext(bad as string), String(bad)).toBe("/portal");
    }
  });
  it("never loops back to the sign-in or sign-up page", () => {
    for (const loop of ["/portal/login", "/portal/login?next=/portal", "/portal/signup", "/portal/signup/x"]) expect(safePortalNext(loop), loop).toBe("/portal");
  });
  it("limits the length", () => {
    expect(safePortalNext("/portal/" + "a".repeat(500))).toBe("/portal");
  });
  it("builds the invitation address with the secret encoded, and it survives a round trip", () => {
    const tok = "abc-_DEF123+/=";
    const p = acceptPath(tok);
    expect(p).toBe("/portal/accept?token=abc-_DEF123%2B%2F%3D");
    expect(safePortalNext(p)).toBe(p);
  });
});
