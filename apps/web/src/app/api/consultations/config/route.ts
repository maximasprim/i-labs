import { NextResponse } from "next/server";

export const dynamic = "force-dynamic";

// Whether booking is open. Failures mean "closed", never an error page.
export async function GET() {
  const base = process.env.API_BASE_URL ?? "http://localhost:8080";
  try {
    const res = await fetch(`${base}/api/v1/consultations/config`, { cache: "no-store", signal: AbortSignal.timeout(4000) });
    const json = res.ok ? await res.json() : null;
    const d = json?.data;
    if (d?.enabled === true) return NextResponse.json({ data: { enabled: true, businessTimezone: String(d.businessTimezone ?? ""), slotMinutes: Number(d.slotMinutes) || 30, maxDaysAhead: Number(d.maxDaysAhead) || 30 } }, { headers: { "Cache-Control": "public, max-age=30" } });
  } catch { /* closed */ }
  return NextResponse.json({ data: { enabled: false } }, { headers: { "Cache-Control": "public, max-age=30" } });
}
