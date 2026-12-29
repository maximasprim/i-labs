import { NextResponse, type NextRequest } from "next/server";
import { jwtExp, cookieOptions, REFRESH_COOKIE, SESSION_COOKIE } from "@/lib/admin/session";
import { CLIENT_COOKIE, CLIENT_REFRESH_COOKIE } from "@/lib/portal/session";
import { refresh } from "@/lib/admin/auth";

// Convenience gate and token refresh for /admin and /portal pages. This is NOT the security boundary:
// every page and API call is authorised again by the Go API using the session token.
const SKIP_ADMIN = ["/admin/login"];
// The portal pages anyone may open: sign in, create an account, and the invitation page (it shows who invited you, then asks you to sign in).
const PUBLIC_PORTAL = ["/portal/login", "/portal/signup", "/portal/accept"];

type Kind = { session: string; refreshCookie: string; login: string; open: string[] };
const ADMIN: Kind = { session: SESSION_COOKIE, refreshCookie: REFRESH_COOKIE, login: "/admin/login", open: SKIP_ADMIN };
const PORTAL: Kind = { session: CLIENT_COOKIE, refreshCookie: CLIENT_REFRESH_COOKIE, login: "/portal/login", open: PUBLIC_PORTAL };

const isOpen = (pathname: string, open: string[]) => open.some((p) => pathname === p || pathname.startsWith(p + "/"));

export async function middleware(req: NextRequest) {
  const { pathname, search } = req.nextUrl;
  const k = pathname.startsWith("/portal") ? PORTAL : ADMIN;
  const harden = (res: NextResponse) => {
    res.headers.set("X-Robots-Tag", "noindex, nofollow");
    res.headers.set("Cache-Control", "no-store");
    // The invitation secret travels in the address of /portal/accept, so portal pages must never leak it in a Referer header to ANOTHER site.
    // "same-origin" does that. Do NOT use "no-referrer": with it browsers send "Origin: null" on form posts, and the same-origin check
    // on sign-in and sign-out would then (correctly) refuse every one of them.
    if (k === PORTAL) res.headers.set("Referrer-Policy", "same-origin");
    return res;
  };
  if (isOpen(pathname, k.open)) return harden(NextResponse.next());

  const session = req.cookies.get(k.session)?.value;
  const exp = jwtExp(session);
  const now = Math.floor(Date.now() / 1000);
  const dest = k === PORTAL ? pathname + search : pathname;
  const toLogin = () => harden(NextResponse.redirect(new URL(`${k.login}?next=${encodeURIComponent(dest)}`, req.url)));

  if (session && exp && exp - now > 30) return harden(NextResponse.next());

  const rt = req.cookies.get(k.refreshCookie)?.value;
  if (!rt) return toLogin();
  const fresh = await refresh(rt);
  if (!fresh) return toLogin();

  // Pass the new token to this request's pages and also store it in the browser.
  req.cookies.set(k.session, fresh.accessToken);
  const res = NextResponse.next({ request: req });
  res.cookies.set(k.session, fresh.accessToken, cookieOptions(fresh.expiresIn));
  if (fresh.refreshToken) res.cookies.set(k.refreshCookie, fresh.refreshToken, cookieOptions(60 * 60 * 24 * 14));
  return harden(res);
}

export const config = { matcher: ["/admin/:path*", "/portal/:path*"] };
