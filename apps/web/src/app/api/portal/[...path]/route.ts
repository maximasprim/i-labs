import { cookies } from "next/headers";
import { NextResponse } from "next/server";
import { sameOrigin } from "@/lib/admin/session";
import { CLIENT_COOKIE } from "@/lib/portal/session";

// Pass-through to the client portal API for the portal's browser code (approving a milestone, accepting an invitation).
// The browser never sees the API address or its token; the API still decides what this person may do on every call.
const ALLOWED = new Set(["me", "projects", "milestones", "invitations", "learning", "invoices", "documents", "change-requests"]);
const SEGMENT = /^[A-Za-z0-9._-]{1,100}$/;
const ANONYMOUS = "invitations/preview"; // the only call that needs no sign-in

async function forward(req: Request, ctx: { params: Promise<{ path: string[] }> }) {
  const segs = (await ctx.params).path;
  if (!segs.length || !ALLOWED.has(segs[0]) || segs.some((s) => !SEGMENT.test(s) || /^\.+$/.test(s))) {
    return NextResponse.json({ error: { code: "not_found", message: "Not found." } }, { status: 404 });
  }
  const write = req.method !== "GET";
  // CSRF: cookies are SameSite=Strict, and writes must also be same-origin and carry a header that cross-site pages cannot send.
  if (write && (!sameOrigin(req) || req.headers.get("x-requested-with") !== "pm-portal")) {
    return NextResponse.json({ error: { code: "forbidden", message: "Request blocked." } }, { status: 403 });
  }
  const path = segs.join("/");
  const token = (await cookies()).get(CLIENT_COOKIE)?.value;
  if (!token && path !== ANONYMOUS) return NextResponse.json({ error: { code: "unauthorized", message: "Sign in to continue." } }, { status: 401 });

  const body = write ? await req.text() : undefined;
  if (body && body.length > 16 * 1024) return NextResponse.json({ error: { code: "too_large", message: "Request too large." } }, { status: 413 });
  const base = process.env.API_BASE_URL ?? "http://localhost:8080";
  let upstream: Response;
  try {
    upstream = await fetch(`${base}/api/v1/portal/${path}${new URL(req.url).search}`, {
      method: req.method,
      headers: { ...(token ? { Authorization: `Bearer ${token}` } : {}), ...(write ? { "Content-Type": "application/json" } : {}) },
      body, cache: "no-store", signal: AbortSignal.timeout(15000),
    });
  } catch {
    return NextResponse.json({ error: { code: "unavailable", message: "The service is unavailable." } }, { status: 503 });
  }
  const disposition = upstream.headers.get("content-disposition"); // keeps a shared file a download, with its name
  return new Response(upstream.body, { status: upstream.status, headers: { ...(disposition ? { "Content-Disposition": disposition } : {}), "Cache-Control": "no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json", "X-Content-Type-Options": "nosniff" } });
}

export { forward as GET, forward as POST };
