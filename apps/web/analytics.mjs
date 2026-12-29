// Analytics settings, read when the site is BUILT. Kept in a plain .mjs file (like csp.mjs) so the build config and the app share one reader.
//
// Off unless NEXT_PUBLIC_ANALYTICS_PROVIDER=plausible AND a valid NEXT_PUBLIC_ANALYTICS_DOMAIN is given. Anything unusable turns analytics OFF,
// never on: a typo must not start sending visitor data, and must not widen the Content Security Policy.
// NEXT_PUBLIC_ANALYTICS_SRC lets a self-hosted Plausible-compatible service be used; it must be an https address without credentials.

const DEFAULT_SRC = "https://plausible.io/js/script.js";
const OFF = { enabled: false };

/**
 * @param {Record<string, string | undefined>} e
 * @returns {{ enabled: false } | { enabled: true, provider: "plausible", domain: string, scriptSrc: string, origin: string }}
 */
export function readAnalytics(e) {
  if ((e.NEXT_PUBLIC_ANALYTICS_PROVIDER ?? "").trim().toLowerCase() !== "plausible") return OFF;
  const domain = (e.NEXT_PUBLIC_ANALYTICS_DOMAIN ?? "").trim().toLowerCase();
  if (!/^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$/.test(domain) || !domain.includes(".")) return OFF;
  let url;
  try { url = new URL((e.NEXT_PUBLIC_ANALYTICS_SRC ?? "").trim() || DEFAULT_SRC); } catch { return OFF; }
  if (url.protocol !== "https:" || url.username || url.password) return OFF;
  return { enabled: true, provider: "plausible", domain, scriptSrc: url.href, origin: url.origin };
}
