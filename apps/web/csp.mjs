// Content Security Policy for the website. Kept in its own file so tests can check exactly what is sent.
//
// Why 'unsafe-inline' for scripts: Next.js writes small inline scripts into every page to start the app. A strict
// per-request nonce would fix that, but it forces every page to be rendered on each request, which turns off static
// generation and the speed that goes with it. This policy still blocks the things that matter most: scripts from any
// other website, plugins, framing by other sites, changing the base address and sending forms elsewhere.
//
// Everything the browser loads comes from this site. Browser calls to the API go through this site's own /api routes
// (connect-src 'self'), and images may come from any https address so that picture links added in the admin keep working.

/**
 * @param {{ dev?: boolean, analyticsOrigin?: string }} [options] analyticsOrigin is the ONE https origin of the configured analytics service.
 * It is added to script-src (to load the script) and connect-src (to send events), and nowhere else. Absent means nothing is added.
 */
export function buildCsp({ dev = false, analyticsOrigin = "" } = {}) {
  const directives = {
    "default-src": ["'self'"],
    "script-src": ["'self'", "'unsafe-inline'", ...(dev ? ["'unsafe-eval'"] : []), ...(analyticsOrigin ? [analyticsOrigin] : [])], // the dev server needs eval for hot reload
    "style-src": ["'self'", "'unsafe-inline'"],
    "img-src": ["'self'", "data:", "blob:", "https:"],
    "font-src": ["'self'", "data:"],
    "connect-src": ["'self'", ...(analyticsOrigin ? [analyticsOrigin] : [])],
    "manifest-src": ["'self'"],
    "object-src": ["'none'"],
    "base-uri": ["'self'"],
    "form-action": ["'self'"],
    "frame-ancestors": ["'none'"],
  };
  return Object.entries(directives).map(([name, values]) => `${name} ${values.join(" ")}`).join("; ");
}

/**
 * The header to send, or null for none.
 * mode: "enforce" (default) blocks violations, "report-only" only reports them in the browser console, "off" sends nothing.
 * Anything else is treated as "enforce", so a typo can never silently switch protection off.
 * @param {string | undefined} mode @param {boolean} [dev] @param {string} [analyticsOrigin]
 */
export function cspHeader(mode, dev = false, analyticsOrigin = "") {
  const m = (mode ?? "enforce").trim().toLowerCase();
  if (m === "off") return null;
  return { key: m === "report-only" ? "Content-Security-Policy-Report-Only" : "Content-Security-Policy", value: buildCsp({ dev, analyticsOrigin }) };
}

/**
 * The policy for files that visitors uploaded and staff download. A file comes from a stranger, so it is never shown as a page:
 * nothing may load or run, and the sandbox removes every privilege even if a browser were to display it. Unlike the page policy
 * above, no setting turns this one off.
 */
export const downloadCsp = { key: "Content-Security-Policy", value: "default-src 'none'; sandbox" };
