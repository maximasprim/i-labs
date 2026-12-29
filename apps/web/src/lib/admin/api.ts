import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { SESSION_COOKIE } from "./session";

export type AdminResult<T> =
  | { status: "ok"; data: T; meta?: { page: number; pageSize: number; total: number } }
  | { status: "forbidden" } | { status: "notfound" } | { status: "invalid"; message: string } | { status: "unavailable" };

/** Server-side call to the staff API with the visitor's session token. Every request is authorised by the API itself. */
export async function adminFetch<T>(path: string, params: Record<string, string | undefined> = {}): Promise<AdminResult<T>> {
  const token = (await cookies()).get(SESSION_COOKIE)?.value;
  if (!token) redirect("/admin/login");
  const qs = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) if (v) qs.set(k, v);
  const base = process.env.API_BASE_URL ?? "http://localhost:8080";
  let res: Response;
  try {
    res = await fetch(`${base}/api/v1/admin${path}${qs.toString() ? `?${qs}` : ""}`, { headers: { Authorization: `Bearer ${token}` }, cache: "no-store", signal: AbortSignal.timeout(8000) });
  } catch {
    return { status: "unavailable" };
  }
  if (res.status === 401) redirect("/admin/login?expired=1");
  if (res.status === 403) return { status: "forbidden" };
  if (res.status === 404) return { status: "notfound" };
  if (res.status === 422) return { status: "invalid", message: (await res.json().catch(() => ({})))?.error?.message ?? "Invalid request." };
  if (!res.ok) return { status: "unavailable" };
  const json = await res.json();
  return { status: "ok", data: json.data as T, meta: json.meta };
}
