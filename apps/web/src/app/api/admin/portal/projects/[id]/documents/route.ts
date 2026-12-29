import { cookies } from "next/headers";
import { NextResponse } from "next/server";
import { sameOrigin, SESSION_COOKIE } from "@/lib/admin/session";
import { readCapped } from "@/lib/readCapped";

export const runtime = "nodejs";

// The ordinary admin pass-through carries only small JSON; a shared document is binary form data.
const HARD_LIMIT = 16 * 1024 * 1024; // the API enforces the real, smaller limit
const fail = (status: number, code: string, message: string) => NextResponse.json({ error: { code, message } }, { status });

export async function POST(req: Request, ctx: { params: Promise<{ id: string }> }) {
  if (!sameOrigin(req) || req.headers.get("x-requested-with") !== "pm-admin") return fail(403, "forbidden", "Request blocked.");
  const token = (await cookies()).get(SESSION_COOKIE)?.value;
  if (!token) return fail(401, "unauthorized", "Sign in to continue.");
  const { id } = await ctx.params;
  if (!/^[A-Za-z0-9-]{1,100}$/.test(id)) return fail(404, "not_found", "Not found.");
  const type = req.headers.get("content-type") ?? "";
  if (!type.toLowerCase().startsWith("multipart/form-data")) return fail(400, "invalid_upload", "The file could not be read.");
  const body = await readCapped(req, HARD_LIMIT);
  if (body === null) return fail(413, "file_too_large", "That file is too large.");
  try {
    const res = await fetch(`${process.env.API_BASE_URL ?? "http://localhost:8080"}/api/v1/admin/portal/projects/${id}/documents`, {
      method: "POST", headers: { Authorization: `Bearer ${token}`, "Content-Type": type }, body, cache: "no-store", signal: AbortSignal.timeout(40000),
    });
    const json = await res.json().catch(() => null);
    return json ? NextResponse.json(json, { status: res.status }) : fail(502, "upstream_error", "We could not save that file.");
  } catch {
    return fail(503, "unavailable", "The service is unavailable.");
  }
}
