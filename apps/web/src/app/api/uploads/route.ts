import { NextResponse } from "next/server";
import { readCapped } from "@/lib/readCapped";

export const runtime = "nodejs";

// A hard ceiling so a hostile request cannot make this server hold an endless body in memory. The API enforces the real,
// smaller limit the operator chose. (Vercel itself refuses bodies above 4.5 MB before they reach this code.)
const HARD_LIMIT = 16 * 1024 * 1024;

const fail = (status: number, code: string, message: string) => NextResponse.json({ error: { code, message } }, { status });

// Server-side proxy: the browser never learns the API origin. Only the file itself is passed on; anything else in the
// request is dropped.
export async function POST(req: Request) {
  const type = req.headers.get("content-type") ?? "";
  if (!type.toLowerCase().startsWith("multipart/form-data")) return fail(400, "invalid_upload", "The file could not be read. Please try again.");
  if (Number(req.headers.get("content-length") ?? "0") > HARD_LIMIT) return fail(413, "file_too_large", "That file is too large.");

  const body = await readCapped(req, HARD_LIMIT);
  if (body === null) return fail(413, "file_too_large", "That file is too large.");

  let file: FormDataEntryValue | null;
  try {
    file = (await new Response(body, { headers: { "content-type": type } }).formData()).get("file");
  } catch {
    return fail(400, "invalid_upload", "The file could not be read. Please try again.");
  }
  if (!(file instanceof File) || !file.name) return fail(400, "invalid_upload", "The file could not be read. Please try again.");

  const out = new FormData();
  out.append("file", file, file.name);
  const base = process.env.API_BASE_URL ?? "http://localhost:8080";
  try {
    const res = await fetch(`${base}/api/v1/uploads`, {
      method: "POST",
      headers: { "X-Forwarded-For": req.headers.get("x-forwarded-for") ?? "" },
      body: out,
      signal: AbortSignal.timeout(45000),
    });
    const json = await res.json().catch(() => null);
    if (!json) return fail(502, "upstream_error", "We could not save that file. Please try again.");
    return NextResponse.json(json, { status: res.status });
  } catch {
    return fail(503, "upstream_unavailable", "We could not reach our servers. Please try again shortly.");
  }
}
