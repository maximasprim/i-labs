export const runtime = "nodejs";

const ID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;

// Published pictures are served on the website's own address, so pages never reveal the API address and the Content Security
// Policy's `img-src 'self'` covers them. A picture never changes (a new one gets a new address), so it is cached for a year,
// at the edge as well as in browsers.
export async function GET(req: Request, props: { params: Promise<{ id: string }> }) {
  const params = await props.params;
  const notFound = () => new Response("Not found", { status: 404, headers: { "Cache-Control": "no-store" } });
  if (!ID.test(params.id)) return notFound();
  const base = process.env.API_BASE_URL ?? "http://localhost:8080";
  const headers: Record<string, string> = {};
  const inm = req.headers.get("if-none-match");
  if (inm) headers["If-None-Match"] = inm;
  let upstream: Response;
  try {
    upstream = await fetch(`${base}/api/v1/media/${params.id}`, { headers, cache: "no-store", signal: AbortSignal.timeout(15000) });
  } catch {
    return new Response("Unavailable", { status: 503, headers: { "Cache-Control": "no-store" } });
  }
  if (upstream.status === 404) return notFound();
  if (upstream.status !== 200 && upstream.status !== 304) return new Response("Unavailable", { status: 502, headers: { "Cache-Control": "no-store" } });
  const out = new Headers({ "Cache-Control": "public, max-age=31536000, s-maxage=31536000, immutable", "X-Content-Type-Options": "nosniff" });
  for (const h of ["etag", "content-type", "content-length"]) {
    const v = upstream.headers.get(h);
    if (v && (upstream.status === 200 || h === "etag")) out.set(h, v);
  }
  return new Response(upstream.status === 304 ? null : upstream.body, { status: upstream.status, headers: out });
}
