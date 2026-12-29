import { NextResponse } from "next/server";

export const dynamic = "force-dynamic";
const DATE = /^\d{4}-\d{2}-\d{2}$/;

export async function GET(req: Request) {
  const url = new URL(req.url);
  const qs = new URLSearchParams();
  for (const k of ["from", "to"]) {
    const v = url.searchParams.get(k);
    if (v) {
      if (!DATE.test(v)) return NextResponse.json({ error: { code: "validation_failed", message: "Dates must look like 2026-10-31." } }, { status: 422 });
      qs.set(k, v);
    }
  }
  const base = process.env.API_BASE_URL ?? "http://localhost:8080";
  try {
    const res = await fetch(`${base}/api/v1/consultations/slots?${qs}`, { cache: "no-store", signal: AbortSignal.timeout(8000) });
    const json = await res.json().catch(() => null);
    if (!json) throw new Error("bad upstream");
    return NextResponse.json(json, { status: res.status, headers: { "Cache-Control": "no-store" } });
  } catch {
    return NextResponse.json({ error: { code: "unavailable", message: "Times could not be loaded right now." } }, { status: 503 });
  }
}
