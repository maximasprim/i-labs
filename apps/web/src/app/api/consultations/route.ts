import { NextResponse } from "next/server";
import { consultSchema } from "@/lib/consultSchema";

export async function POST(req: Request) {
  const body = await req.json().catch(() => null);
  const parsed = consultSchema.safeParse(body);
  if (!parsed.success) {
    const fields: Record<string, string> = {};
    for (const i of parsed.error.issues) fields[String(i.path[0])] = i.message;
    return NextResponse.json({ error: { code: "validation_failed", message: "Some fields need attention.", fields } }, { status: 422 });
  }
  const base = process.env.API_BASE_URL ?? "http://localhost:8080";
  try {
    const res = await fetch(`${base}/api/v1/consultations`, {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-Forwarded-For": req.headers.get("x-forwarded-for") ?? "" },
      body: JSON.stringify(parsed.data), cache: "no-store", signal: AbortSignal.timeout(15000),
    });
    const json = await res.json().catch(() => null);
    if (!json) throw new Error("bad upstream");
    return NextResponse.json(json, { status: res.status, headers: { "Cache-Control": "no-store" } });
  } catch {
    return NextResponse.json({ error: { code: "unavailable", message: "We could not reach our servers. Please try again shortly." } }, { status: 503 });
  }
}
