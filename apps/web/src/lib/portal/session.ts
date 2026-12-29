// Client portal sessions use their OWN cookies, never the staff ones, so a staff session and a client session cannot be mixed up.
export const CLIENT_COOKIE = "pm_client";
export const CLIENT_REFRESH_COOKIE = "pm_client_refresh";

/**
 * Where to go after signing in. Only same-site portal paths are accepted (no open redirects), and a query string is allowed
 * because the invitation page lives at /portal/accept?token=...
 */
export function safePortalNext(next: string | null | undefined): string {
  if (!next || next.length > 400) return "/portal";
  if (!/^\/portal(?:\/[A-Za-z0-9._~\-/]*)?(?:\?[A-Za-z0-9._~\-=&%]*)?$/.test(next)) return "/portal";
  if (next.includes("..") || next.includes("//") || /^\/portal\/(login|signup)(?:[/?]|$)/.test(next)) return "/portal";
  return next;
}

/** The invitation page URL for a secret, used to come back to it after signing in or creating an account. */
export const acceptPath = (token: string) => `/portal/accept?token=${encodeURIComponent(token)}`;
