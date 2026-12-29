import { NextResponse } from "next/server";

// Must run on every request: evaluating it at build time would freeze the answer from a moment when no API existed.
export const dynamic = "force-dynamic";

// Tells the chat button whether the assistant is switched on. Failures simply mean "not enabled".
export async function GET() {
  const base = process.env.API_BASE_URL ?? "http://localhost:8080";
  let enabled = false;
  let retentionDays = 0; // how long chats are saved for staff review; 0 means they are not saved
  try {
    const res = await fetch(`${base}/api/v1/assistant/status`, { next: { revalidate: 30 }, signal: AbortSignal.timeout(4000) });
    if (res.ok) {
      const data = (await res.json())?.data;
      enabled = data?.enabled === true;
      if (enabled && Number.isInteger(data?.retentionDays) && data.retentionDays > 0 && data.retentionDays <= 365) retentionDays = data.retentionDays;
    }
  } catch { /* leave disabled */ }
  return NextResponse.json({ data: { enabled, retentionDays } }, { headers: { "Cache-Control": "public, max-age=30" } });
}
