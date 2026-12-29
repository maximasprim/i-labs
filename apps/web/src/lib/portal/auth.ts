import { devLoginEnabled, type AuthResult } from "@/lib/admin/auth";

// Client sign-in uses the same Supabase project as staff sign-in. Locally (no Supabase configured and ADMIN_DEV_LOGIN on) a
// development stand-in is used instead, in the same way as for staff. It never exists in production.
const supabase = () => {
  const url = process.env.SUPABASE_URL?.replace(/\/$/, "");
  const key = process.env.SUPABASE_ANON_KEY;
  return url && key ? { url, key } : null;
};
const api = () => process.env.API_BASE_URL ?? "http://localhost:8080";
const GENERIC = "Email or password is incorrect.";

export async function authenticateClient(email: string, password: string): Promise<AuthResult> {
  const sb = supabase();
  try {
    if (sb) {
      const res = await fetch(`${sb.url}/auth/v1/token?grant_type=password`, {
        method: "POST", headers: { apikey: sb.key, "Content-Type": "application/json" },
        body: JSON.stringify({ email, password }), signal: AbortSignal.timeout(8000),
      });
      if (!res.ok) return { ok: false, message: GENERIC };
      const j = await res.json();
      return { ok: true, accessToken: j.access_token, refreshToken: j.refresh_token, expiresIn: j.expires_in ?? 3600 };
    }
    if (devLoginEnabled()) {
      const res = await fetch(`${api()}/api/v1/dev/portal-login`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ email }), signal: AbortSignal.timeout(8000) });
      if (!res.ok) return { ok: false, message: GENERIC };
      const j = (await res.json()).data;
      return { ok: true, accessToken: j.accessToken, expiresIn: Math.max(60, Math.floor((new Date(j.expiresAt).getTime() - Date.now()) / 1000)) };
    }
    return { ok: false, message: "Sign-in is not configured for this environment." };
  } catch {
    return { ok: false, message: "We could not reach the sign-in service. Try again shortly." };
  }
}

export type SignupResult =
  | { ok: true; signedIn: true; accessToken: string; refreshToken?: string; expiresIn: number }
  | { ok: true; signedIn: false } // an account was requested; the person must confirm their email, then sign in
  | { ok: false; message: string };

/**
 * Creates a client login. With Supabase this needs email confirmation to be switched on there: accepting an invitation requires a
 * CONFIRMED email, so an unconfirmed account can never join an organization. The reply never says whether an email already has an account.
 */
export async function signUpClient(email: string, password: string): Promise<SignupResult> {
  const sb = supabase();
  try {
    if (sb) {
      const res = await fetch(`${sb.url}/auth/v1/signup`, {
        method: "POST", headers: { apikey: sb.key, "Content-Type": "application/json" },
        body: JSON.stringify({ email, password }), signal: AbortSignal.timeout(8000),
      });
      if (!res.ok) return { ok: false, message: "We could not create the account. Use a password of at least 8 characters, or sign in if you already have one." };
      const j = await res.json().catch(() => ({}));
      if (j.access_token) return { ok: true, signedIn: true, accessToken: j.access_token, refreshToken: j.refresh_token, expiresIn: j.expires_in ?? 3600 };
      return { ok: true, signedIn: false };
    }
    if (devLoginEnabled()) {
      const made = await fetch(`${api()}/api/v1/dev/portal-signup`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ email }), signal: AbortSignal.timeout(8000) });
      if (!made.ok) return { ok: false, message: "Enter a valid email address." };
      const signedIn = await authenticateClient(email, password);
      return signedIn.ok ? { ok: true, signedIn: true, accessToken: signedIn.accessToken, expiresIn: signedIn.expiresIn } : { ok: false, message: signedIn.message };
    }
    return { ok: false, message: "Sign-up is not configured for this environment." };
  } catch {
    return { ok: false, message: "We could not reach the sign-in service. Try again shortly." };
  }
}
