import { NextResponse } from "next/server";
import { z } from "@/lib/zod";

const schema = z.object({ sessionId: z.string().min(20).max(64).regex(/^[A-Za-z0-9_-]+$/) }).strict();

export async function POST(req: Request) {
  const parsed = schema.safeParse(await req.json().catch(() => null));
  if (!parsed.success) return NextResponse.json({ error: { code: "validation_failed", message: "Start a chat first." } }, { status: 422 });
  const base = process.env.API_BASE_URL ?? "http://localhost:8080";
  try {
    const res = await fetch(`${base}/api/v1/assistant/brief`, {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-Forwarded-For": req.headers.get("x-forwarded-for") ?? "" },
      body: JSON.stringify(parsed.data), cache: "no-store", signal: AbortSignal.timeout(45000),
    });
    const json = await res.json().catch(() => null);
    if (!json) throw new Error("bad upstream");
    return NextResponse.json(json, { status: res.status, headers: { "Cache-Control": "no-store" } });
  } catch {
    return NextResponse.json({ error: { code: "unavailable", message: "The assistant is not available right now." } }, { status: 503 });
  }
}
