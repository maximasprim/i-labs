import { cookies } from "next/headers";
import { revalidateTag } from "next/cache";
import { NextResponse } from "next/server";
import { sameOrigin, SESSION_COOKIE } from "@/lib/admin/session";

// Authenticated pass-through to the staff API for the admin UI's browser code.
// The browser never sees the API address or the token; the API still authorises every call.
const ALLOWED = new Set(["me", "payments", "academy", "dashboard", "staff", "leads", "articles", "projects", "products", "services", "industries", "faqs", "technologies", "assistant", "reports", "scoring", "settings", "portal", "consultations", "conversations", "team", "uploads", "media"]);
// Writes to these refresh the public site at once. "settings" holds the company contact details shown in the footer and on the contact page.
const CONTENT = new Set(["articles", "projects", "products", "services", "industries", "faqs", "technologies", "settings"]);
const SEGMENT = /^[A-Za-z0-9._-]{1,100}$/;

async function forward(req: Request, ctx: { params: Promise<{ path: string[] }> }) {
  const segs = (await ctx.params).path;
  if (!segs.length || !ALLOWED.has(segs[0]) || segs.some((s) => !SEGMENT.test(s) || /^\.+$/.test(s))) {
    return NextResponse.json({ error: { code: "not_found", message: "Not found." } }, { status: 404 });
  }
  const write = req.method !== "GET";
  // CSRF: cookies are SameSite=Strict, and writes must also be same-origin and carry a header that cross-site pages cannot send.
  if (write && (!sameOrigin(req) || req.headers.get("x-requested-with") !== "pm-admin")) {
    return NextResponse.json({ error: { code: "forbidden", message: "Request blocked." } }, { status: 403 });
  }
  const token = (await cookies()).get(SESSION_COOKIE)?.value;
  if (!token) return NextResponse.json({ error: { code: "unauthorized", message: "Sign in to continue." } }, { status: 401 });

  const base = process.env.API_BASE_URL ?? "http://localhost:8080";
  const search = new URL(req.url).search;
  const body = write ? await req.text() : undefined;
  if (body && body.length > 256 * 1024) return NextResponse.json({ error: { code: "too_large", message: "Request too large." } }, { status: 413 });

  let upstream: Response;
  try {
    upstream = await fetch(`${base}/api/v1/admin/${segs.join("/")}${search}`, {
      method: req.method,
      headers: { Authorization: `Bearer ${token}`, ...(write ? { "Content-Type": "application/json" } : {}) },
      body, cache: "no-store", signal: AbortSignal.timeout(15000),
    });
  } catch {
    return NextResponse.json({ error: { code: "unavailable", message: "The service is unavailable." } }, { status: 503 });
  }
  if (write && upstream.ok && (CONTENT.has(segs[0]) || ["settings/home", "settings/careers"].includes(segs.join("/")))) revalidateTag("content"); // publish immediately

  // Files from visitors pass through here for staff to download. Whatever they contain, the browser must treat them as
  // a plain download: never sniff a type, never run anything inside.
  const headers = new Headers({ "Cache-Control": "no-store", "X-Content-Type-Options": "nosniff", "Content-Security-Policy": "default-src 'none'; sandbox" });
  for (const h of ["content-type", "content-disposition"]) {
    const v = upstream.headers.get(h);
    if (v) headers.set(h, v);
  }
  return new Response(upstream.body, { status: upstream.status, headers });
}

export { forward as GET, forward as POST, forward as PUT, forward as PATCH, forward as DELETE };
