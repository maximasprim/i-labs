import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { CLIENT_COOKIE } from "./session";

export type PortalResult<T> = { status: "ok"; data: T } | { status: "no_organization" } | { status: "notfound" } | { status: "gone" } | { status: "unavailable" };

const base = () => process.env.API_BASE_URL ?? "http://localhost:8080";

/** Server-side call to the client portal API with the visitor's own token. The API decides what they may see on every request. */
export async function portalFetch<T>(path: string): Promise<PortalResult<T>> {
  const token = (await cookies()).get(CLIENT_COOKIE)?.value;
  if (!token) redirect("/portal/login");
  let res: Response;
  try {
    res = await fetch(`${base()}/api/v1/portal${path}`, { headers: { Authorization: `Bearer ${token}` }, cache: "no-store", signal: AbortSignal.timeout(8000) });
  } catch {
    return { status: "unavailable" };
  }
  if (res.status === 401) redirect("/portal/login?expired=1");
  if (res.status === 403) return { status: "no_organization" };
  if (res.status === 404) return { status: "notfound" };
  if (!res.ok) return { status: "unavailable" };
  return { status: "ok", data: (await res.json()).data as T };
}

/** The anonymous invitation preview: who is inviting you, before you sign in. */
export async function previewInvitation<T>(token: string): Promise<PortalResult<T>> {
  try {
    const res = await fetch(`${base()}/api/v1/portal/invitations/preview`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ token }), cache: "no-store", signal: AbortSignal.timeout(8000) });
    if (res.status === 410) return { status: "gone" };
    if (!res.ok) return { status: "unavailable" };
    return { status: "ok", data: (await res.json()).data as T };
  } catch {
    return { status: "unavailable" };
  }
}
