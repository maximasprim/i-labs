export type Sent = { ok: boolean; status: number; json: { data?: unknown; error?: { code?: string; message?: string; fields?: Record<string, string> } } };

/** A write from the admin screens, through the website's own proxy. An ended session sends the person back to sign in. */
export async function adminSend(method: "POST" | "PATCH" | "PUT" | "DELETE", path: string, body?: unknown): Promise<Sent | null> {
  const res = await fetch(`/api/admin${path}`, { method, headers: { "Content-Type": "application/json", "X-Requested-With": "pm-admin" }, body: body === undefined ? undefined : JSON.stringify(body) });
  if (res.status === 401) { window.location.href = "/admin/login?expired=1"; return null; }
  return { ok: res.ok, status: res.status, json: await res.json().catch(() => ({})) };
}

export const message = (r: Sent, fallback: string) => r.json.error?.message ?? fallback;
export const fieldsOf = (r: Sent): Record<string, string> => r.json.error?.fields ?? {};
