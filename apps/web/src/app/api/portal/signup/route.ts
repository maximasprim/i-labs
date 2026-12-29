import { NextResponse } from "next/server";
import { signUpClient } from "@/lib/portal/auth";
import { CLIENT_COOKIE, CLIENT_REFRESH_COOKIE, safePortalNext } from "@/lib/portal/session";
import { cookieOptions, sameOrigin } from "@/lib/admin/session";
import { clientIp, limited } from "@/lib/portal/limit";

const to = (req: Request, q: string, next: string) => NextResponse.redirect(new URL(`/portal/signup?${q}${next !== "/portal" ? `&next=${encodeURIComponent(next)}` : ""}`, req.url), 303);

export async function POST(req: Request) {
  if (!sameOrigin(req)) return NextResponse.json({ error: "forbidden" }, { status: 403 });
  const form = await req.formData().catch(() => null);
  const next = safePortalNext(String(form?.get("next") ?? ""));
  if (limited(`signup:${clientIp(req)}`, 5)) return to(req, "error=rate", next);
  const email = String(form?.get("email") ?? "").trim().slice(0, 200);
  const password = String(form?.get("password") ?? "").slice(0, 200);
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) return to(req, "error=email", next);
  if (password.length < 8) return to(req, "error=password", next);

  const result = await signUpClient(email, password);
  if (!result.ok) return to(req, `error=${result.message.includes("reach") ? "unavailable" : result.message.includes("not configured") ? "config" : "failed"}`, next);
  // Needs confirmation: say so without revealing whether the address already had an account.
  if (!result.signedIn) return to(req, "sent=1", next);

  const res = NextResponse.redirect(new URL(next, req.url), 303);
  res.cookies.set(CLIENT_COOKIE, result.accessToken, cookieOptions(result.expiresIn));
  if (result.refreshToken) res.cookies.set(CLIENT_REFRESH_COOKIE, result.refreshToken, cookieOptions(60 * 60 * 24 * 14));
  return res;
}
