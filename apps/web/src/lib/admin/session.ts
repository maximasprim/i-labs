// Session cookies hold the Supabase access token (and refresh token). They are httpOnly so page scripts can never read them.
export const SESSION_COOKIE = "pm_session";
export const REFRESH_COOKIE = "pm_refresh";

/** Reads the exp claim WITHOUT verifying the signature. Used only to decide when to refresh; the API verifies every request. */
export function jwtExp(token: string | undefined): number | null {
  if (!token) return null;
  const part = token.split(".")[1];
  if (!part) return null;
  try {
    const json = atob(part.replace(/-/g, "+").replace(/_/g, "/").padEnd(Math.ceil(part.length / 4) * 4, "="));
    const exp = JSON.parse(json).exp;
    return typeof exp === "number" ? exp : null;
  } catch {
    return null;
  }
}

export function cookieOptions(maxAgeSeconds: number) {
  return { httpOnly: true, sameSite: "strict" as const, secure: process.env.NODE_ENV === "production", path: "/", maxAge: Math.max(0, Math.floor(maxAgeSeconds)) };
}

/** Only same-site admin paths are allowed as a post-login destination (prevents open redirects). */
export function safeNext(next: string | null | undefined): string {
  if (!next || !(next === "/admin" || next.startsWith("/admin/")) || next.includes("\\") || next.includes("..") || next.startsWith("/admin/login")) return "/admin";
  return next;
}

/** Same-origin check for state-changing requests. A missing Origin is allowed (non-browser clients); a mismatched one is not. */
export function sameOrigin(req: Request): boolean {
  const origin = req.headers.get("origin");
  if (!origin) return true;
  const host = req.headers.get("x-forwarded-host") ?? req.headers.get("host");
  try {
    return new URL(origin).host === host;
  } catch {
    return false;
  }
}

/** Reads the aal claim WITHOUT verifying. Used only to choose which page to show; the API enforces the rule. */
export function hasSecondFactor(token: string): boolean {
  try {
    const part = token.split(".")[1].replace(/-/g, "+").replace(/_/g, "/");
    return JSON.parse(atob(part.padEnd(Math.ceil(part.length / 4) * 4, "="))).aal === "aal2";
  } catch {
    return false;
  }
}
