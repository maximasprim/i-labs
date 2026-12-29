import { cookies } from "next/headers";
import { NextResponse } from "next/server";
import { sameOrigin, SESSION_COOKIE } from "@/lib/admin/session";
import { readCapped } from "@/lib/readCapped";
import { GET as passThrough } from "../[...path]/route";

export const runtime = "nodejs";

// Listing goes through the ordinary admin pass-through. Adding a picture needs this route, because the pass-through only carries
// small JSON bodies as text and a picture is binary form data.
export const GET = (req: Request) => passThrough(req, { params: Promise.resolve({ path: ["media"] }) });

const HARD_LIMIT = 16 * 1024 * 1024; // the API enforces the real, smaller limit
const fail = (status: number, code: string, message: string) => NextResponse.json({ error: { code, message } }, { status });

export async function POST(req: Request) {
  // The same anti-forgery rules as every other admin write: same site, and a header other sites cannot send.
  if (!sameOrigin(req) || req.headers.get("x-requested-with") !== "pm-admin") return fail(403, "forbidden", "Request blocked.");
  const token = (await cookies()).get(SESSION_COOKIE)?.value;
  if (!token) return fail(401, "unauthorized", "Sign in to continue.");
  const type = req.headers.get("content-type") ?? "";
  if (!type.toLowerCase().startsWith("multipart/form-data")) return fail(400, "invalid_upload", "The picture could not be read. Please try again.");
  if (Number(req.headers.get("content-length") ?? "0") > HARD_LIMIT) return fail(413, "file_too_large", "That picture is too large.");
  const body = await readCapped(req, HARD_LIMIT);
  if (body === null) return fail(413, "file_too_large", "That picture is too large.");

  const base = process.env.API_BASE_URL ?? "http://localhost:8080";
  try {
    const res = await fetch(`${base}/api/v1/admin/media`, {
      method: "POST", headers: { Authorization: `Bearer ${token}`, "Content-Type": type }, body, cache: "no-store", signal: AbortSignal.timeout(40000),
    });
    if (res.status === 401) return fail(401, "unauthorized", "Sign in to continue.");
    const json = await res.json().catch(() => null);
    if (!json) return fail(502, "upstream_error", "We could not save that picture. Please try again.");
    return NextResponse.json(json, { status: res.status, headers: { "Cache-Control": "no-store" } });
  } catch {
    return fail(503, "unavailable", "The service is unavailable.");
  }
}
