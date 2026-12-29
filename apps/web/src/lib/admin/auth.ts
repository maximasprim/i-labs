export type Tokens = { accessToken: string; refreshToken?: string; expiresIn: number };
export type AuthResult = ({ ok: true } & Tokens) | { ok: false; message: string };

const supabase = () => {
  const url = process.env.SUPABASE_URL?.replace(/\/$/, "");
  const key = process.env.SUPABASE_ANON_KEY;
  return url && key ? { url, key } : null;
};

export const supabaseConfigured = () => supabase() !== null;
export const devLoginEnabled = () => !supabase() && process.env.ADMIN_DEV_LOGIN === "true" && process.env.NODE_ENV !== "production";

const GENERIC = "Email or password is incorrect.";

/** Signs a staff member in. The message never reveals whether the email exists. */
export async function authenticate(email: string, password: string): Promise<AuthResult> {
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
      const base = process.env.API_BASE_URL ?? "http://localhost:8080";
      const res = await fetch(`${base}/api/v1/dev/login`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ email }), signal: AbortSignal.timeout(8000) });
      if (!res.ok) return { ok: false, message: GENERIC };
      const j = (await res.json()).data;
      return { ok: true, accessToken: j.accessToken, expiresIn: Math.max(60, Math.floor((new Date(j.expiresAt).getTime() - Date.now()) / 1000)) };
    }
    return { ok: false, message: "Sign-in is not configured for this environment." };
  } catch {
    return { ok: false, message: "We could not reach the sign-in service. Try again shortly." };
  }
}

export async function refresh(refreshToken: string): Promise<Tokens | null> {
  const sb = supabase();
  if (!sb) return null;
  try {
    const res = await fetch(`${sb.url}/auth/v1/token?grant_type=refresh_token`, {
      method: "POST", headers: { apikey: sb.key, "Content-Type": "application/json" },
      body: JSON.stringify({ refresh_token: refreshToken }), signal: AbortSignal.timeout(8000),
    });
    if (!res.ok) return null;
    const j = await res.json();
    return { accessToken: j.access_token, refreshToken: j.refresh_token, expiresIn: j.expires_in ?? 3600 };
  } catch {
    return null;
  }
}
