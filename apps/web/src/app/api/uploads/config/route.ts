import { NextResponse } from "next/server";

export const dynamic = "force-dynamic";

// Whether the form should offer file attachments, and the limits to describe. If the API cannot be reached or answers
// anything unexpected the answer is "off": the form must keep working without attachments.
export async function GET() {
  const base = process.env.API_BASE_URL ?? "http://localhost:8080";
  try {
    const res = await fetch(`${base}/api/v1/uploads/config`, { cache: "no-store", signal: AbortSignal.timeout(4000) });
    const json = await res.json();
    if (res.ok) return NextResponse.json(json, { headers: { "Cache-Control": "no-store" } });
  } catch {
    /* fall through */
  }
  return NextResponse.json({ data: { enabled: false } }, { headers: { "Cache-Control": "no-store" } });
}
