import { NextResponse } from "next/server";
import { sameOrigin } from "@/lib/admin/session";
import { CLIENT_COOKIE, CLIENT_REFRESH_COOKIE } from "@/lib/portal/session";

export async function POST(req: Request) {
  if (!sameOrigin(req)) return NextResponse.json({ error: "forbidden" }, { status: 403 });
  const res = NextResponse.redirect(new URL("/portal/login", req.url), 303);
  res.cookies.set(CLIENT_COOKIE, "", { path: "/", maxAge: 0 });
  res.cookies.set(CLIENT_REFRESH_COOKIE, "", { path: "/", maxAge: 0 });
  return res;
}
