import { NextResponse } from "next/server";
import { authenticateClient } from "@/lib/portal/auth";
import { CLIENT_COOKIE, CLIENT_REFRESH_COOKIE, safePortalNext } from "@/lib/portal/session";
import { cookieOptions, sameOrigin } from "@/lib/admin/session";
import { clientIp, limited } from "@/lib/portal/limit";

const back = (req: Request, error: string, next: string) => NextResponse.redirect(new URL(`/portal/login?error=${error}${next !== "/portal" ? `&next=${encodeURIComponent(next)}` : ""}`, req.url), 303);

export async function POST(req: Request) {
  if (!sameOrigin(req)) return NextResponse.json({ error: "forbidden" }, { status: 403 });
  const form = await req.formData().catch(() => null);
  const next = safePortalNext(String(form?.get("next") ?? ""));
  if (limited(`login:${clientIp(req)}`)) return back(req, "rate", next);
  const email = String(form?.get("email") ?? "").trim().slice(0, 200);
  const password = String(form?.get("password") ?? "").slice(0, 200);
  if (!email) return back(req, "invalid", next);

  const result = await authenticateClient(email, password);
  if (!result.ok) return back(req, result.message.startsWith("We could not") ? "unavailable" : result.message.includes("not configured") ? "config" : "invalid", next);

  const res = NextResponse.redirect(new URL(next, req.url), 303);
  res.cookies.set(CLIENT_COOKIE, result.accessToken, cookieOptions(result.expiresIn));
  if (result.refreshToken) res.cookies.set(CLIENT_REFRESH_COOKIE, result.refreshToken, cookieOptions(60 * 60 * 24 * 14));
  return res;
}
