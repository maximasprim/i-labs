import type { Meta } from "./types";

// "unavailable" (API down) is deliberately different from "ok with no items" (nothing published yet).
export type ApiResult<T> = { status: "ok"; data: T; meta?: Meta } | { status: "notfound" } | { status: "unavailable" };

export async function api<T>(path: string, params: Record<string, string | undefined> = {}): Promise<ApiResult<T>> {
  const qs = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) if (v) qs.set(k, v);
  const base = process.env.API_BASE_URL ?? "http://localhost:8080";
  const url = `${base}/api/v1${path}${qs.toString() ? `?${qs}` : ""}`;
  try {
    const res = await fetch(url, { next: { revalidate: 60, tags: ["content"] }, signal: AbortSignal.timeout(6000) });
    if (res.status === 404) return { status: "notfound" };
    if (!res.ok) return { status: "unavailable" };
    const json = await res.json();
    return { status: "ok", data: json.data as T, meta: json.meta };
  } catch {
    return { status: "unavailable" };
  }
}

/** Every published slug for a list endpoint, for the sitemap. Returns [] when the API is unreachable. */
export async function allSlugs(path: string): Promise<string[]> {
  const out: string[] = [];
  for (let page = 1; page <= 20; page++) {
    const r = await api<{ slug: string }[]>(path, { page: String(page), pageSize: "50" });
    if (r.status !== "ok") break;
    out.push(...r.data.map((i) => i.slug));
    if (!r.meta || page * r.meta.pageSize >= r.meta.total) break;
  }
  return out;
}
