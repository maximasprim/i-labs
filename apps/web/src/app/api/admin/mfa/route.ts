import { cookies } from "next/headers";
import { NextResponse } from "next/server";
import { cookieOptions, REFRESH_COOKIE, sameOrigin, SESSION_COOKIE } from "@/lib/admin/session";

// Two-step sign-in through Supabase's authenticator-app factors. The secret is shown once, at set-up.
const fail = (status: number, message: string) => NextResponse.json({ error: { message } }, { status });
type Factor = { id: string; factor_type: string; status: string };

export async function POST(req: Request) {
  if (!sameOrigin(req) || req.headers.get("x-requested-with") !== "pm-admin") return fail(403, "Request blocked.");
  const base = process.env.SUPABASE_URL?.replace(/\/$/, "");
  const apikey = process.env.SUPABASE_ANON_KEY;
  if (!base || !apikey) return fail(503, "Two-step sign-in needs Supabase to be configured.");
  const token = (await cookies()).get(SESSION_COOKIE)?.value;
  if (!token) return fail(401, "Sign in again.");
  const { code } = (await req.json().catch(() => ({}))) as { code?: string };

  const call = (path: string, method = "GET", body?: unknown) => fetch(`${base}/auth/v1${path}`, {
    method, headers: { apikey, Authorization: `Bearer ${token}`, "Content-Type": "application/json" },
    body: body ? JSON.stringify(body) : undefined, cache: "no-store", signal: AbortSignal.timeout(10000),
  });
  try {
    const user = await call("/user");
    if (!user.ok) return fail(401, "Sign in again.");
    const factors = (((await user.json()).factors ?? []) as Factor[]).filter((f) => f.factor_type === "totp");
    const verified = factors.find((f) => f.status === "verified");

    // No code: say what the person has to do next.
    if (code === undefined) {
      if (verified) return NextResponse.json({ factorId: verified.id });
      for (const f of factors) await call(`/factors/${encodeURIComponent(f.id)}`, "DELETE"); // abandoned set-ups
      const res = await call("/factors", "POST", { factor_type: "totp", friendly_name: "PriMus admin" });
      if (!res.ok) return fail(502, "Could not start the set-up.");
      const f = await res.json();
      return NextResponse.json({ factorId: f.id, secret: f.totp.secret, uri: f.totp.uri });
    }

    if (!/^\d{6}$/.test(code)) return fail(422, "Enter the 6-digit code.");
    const factor = verified ?? factors[0];
    if (!factor) return fail(409, "Start the set-up again.");
    const path = `/factors/${encodeURIComponent(factor.id)}`;
    const challenge = await call(`${path}/challenge`, "POST", {});
    if (!challenge.ok) return fail(challenge.status === 429 ? 429 : 502, "Could not check the code. Try again shortly.");
    const res = await call(`${path}/verify`, "POST", { challenge_id: (await challenge.json()).id, code });
    if (!res.ok) return fail(res.status === 429 ? 429 : 422, "That code was not accepted.");
    const s = await res.json();
    const out = NextResponse.json({ done: true });
    out.cookies.set(SESSION_COOKIE, s.access_token, cookieOptions(s.expires_in));
    if (s.refresh_token) out.cookies.set(REFRESH_COOKIE, s.refresh_token, cookieOptions(60 * 60 * 24 * 14));
    return out;
  } catch {
    return fail(503, "The sign-in service is unavailable.");
  }
}
