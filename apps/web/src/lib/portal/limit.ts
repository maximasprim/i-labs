// A light per-IP limit for sign-in and sign-up on top of Supabase's own protection. Per server instance; a shared limiter can replace it.
const hits = new Map<string, { n: number; reset: number }>();

export function limited(ip: string, max = 10, windowMs = 60_000): boolean {
  const now = Date.now();
  if (hits.size > 5000) for (const [k, v] of hits) if (now > v.reset) hits.delete(k); // keep the table small
  const h = hits.get(ip);
  if (!h || now > h.reset) { hits.set(ip, { n: 1, reset: now + windowMs }); return false; }
  return ++h.n > max;
}

export const clientIp = (req: Request) => (req.headers.get("x-forwarded-for") ?? "unknown").split(",")[0].trim();
