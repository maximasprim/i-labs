import { NextResponse } from "next/server";
import { authenticate } from "@/lib/admin/auth";
import { cookieOptions, REFRESH_COOKIE, safeNext, sameOrigin, SESSION_COOKIE } from "@/lib/admin/session";

// Light per-IP limit on top of Supabase's own protection. Per server instance; a shared limiter can replace it later.
const hits = new Map<string, { n: number; reset: number }>();
function limited(ip: string): boolean {
  const now = Date.now();
  const h = hits.get(ip);
  if (!h || now > h.reset) { hits.set(ip, { n: 1, reset: now + 60_000 }); return false; }
  return ++h.n > 10;
}

const back = (req: Request, error: string) => NextResponse.redirect(new URL(`/admin/login?error=${error}`, req.url), 303);

export async function POST(req: Request) {
  if (!sameOrigin(req)) return NextResponse.json({ error: "forbidden" }, { status: 403 });
  const ip = (req.headers.get("x-forwarded-for") ?? "unknown").split(",")[0].trim();
  if (limited(ip)) return back(req, "rate");

  const form = await req.formData().catch(() => null);
  const email = String(form?.get("email") ?? "").trim().slice(0, 200);
  const password = String(form?.get("password") ?? "").slice(0, 200);
  if (!email) return back(req, "invalid");

  const result = await authenticate(email, password);
  if (!result.ok) return back(req, result.message.startsWith("We could not") ? "unavailable" : result.message.includes("not configured") ? "config" : "invalid");

  const res = NextResponse.redirect(new URL(safeNext(String(form?.get("next") ?? "")), req.url), 303);
  res.cookies.set(SESSION_COOKIE, result.accessToken, cookieOptions(result.expiresIn));
  if (result.refreshToken) res.cookies.set(REFRESH_COOKIE, result.refreshToken, cookieOptions(60 * 60 * 24 * 14));
  return res;
}
