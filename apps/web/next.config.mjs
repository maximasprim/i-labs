import { cspHeader, downloadCsp } from "./csp.mjs";
import { readAnalytics } from "./analytics.mjs";

const securityHeaders = [
  { key: "X-Content-Type-Options", value: "nosniff" },
  { key: "X-Frame-Options", value: "DENY" },
  { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
  { key: "Permissions-Policy", value: "camera=(), microphone=(), geolocation=()" },
  { key: "Strict-Transport-Security", value: "max-age=63072000; includeSubDomains" },
];

/** @type {import('next').NextConfig} */
const nextConfig = {
  poweredByHeader: false,
  output: "standalone",
  async headers() {
    // CSP_MODE: "enforce" (default), "report-only" or "off". It is read when the site is built (see docs/deployment).
    const analytics = readAnalytics(process.env);
    const csp = cspHeader(process.env.CSP_MODE, process.env.NODE_ENV !== "production", analytics.enabled ? analytics.origin : "");
    // Files staff download, and the pictures served from /media, get their own, stricter policy (never the page policy, which would
    // replace it), so the page rule leaves those paths out.
    return [
      { source: "/((?!api/admin/uploads/|api/portal/documents/|api/admin/portal/documents/|media/).*)", headers: csp ? [...securityHeaders, csp] : securityHeaders },
      { source: "/api/admin/uploads/:path*", headers: [...securityHeaders, downloadCsp] },
      { source: "/media/:path*", headers: [...securityHeaders, downloadCsp] },
      { source: "/api/admin/portal/documents/:path*", headers: [...securityHeaders, downloadCsp] },
      { source: "/api/portal/documents/:path*", headers: [...securityHeaders, downloadCsp] },
    ];
  },
};
export default nextConfig;
