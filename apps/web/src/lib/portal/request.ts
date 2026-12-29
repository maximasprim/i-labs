export type Sent = { ok: boolean; status: number; json: { data?: unknown; error?: { code?: string; message?: string; fields?: Record<string, string> } } };

/** A call from the portal's browser code, through the website's own proxy. An ended session sends the person back to sign in. */
export async function portalSend(method: "POST" | "GET", path: string, body?: unknown, returnTo?: string): Promise<Sent | null> {
  const res = await fetch(`/api/portal${path}`, { method, headers: { "Content-Type": "application/json", "X-Requested-With": "pm-portal" }, body: body === undefined ? undefined : JSON.stringify(body) });
  if (res.status === 401) {
    window.location.href = `/portal/login?expired=1${returnTo ? `&next=${encodeURIComponent(returnTo)}` : ""}`;
    return null;
  }
  return { ok: res.ok, status: res.status, json: await res.json().catch(() => ({})) };
}
