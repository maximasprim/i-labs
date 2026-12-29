import { NextResponse } from "next/server";
import { z } from "@/lib/zod";

// Public chat endpoint. The browser talks only to this route; it never learns the API or AI service addresses.
const schema = z.object({
  message: z.string().trim().min(1).max(1000),
  sessionId: z.string().max(64).optional(),
}).strict();

export async function POST(req: Request) {
  const body = await req.json().catch(() => null);
  const parsed = schema.safeParse(body);
  if (!parsed.success) {
    return NextResponse.json({ error: { code: "validation_failed", message: "Write a message of up to 1000 characters." } }, { status: 422 });
  }
  const base = process.env.API_BASE_URL ?? "http://localhost:8080";
  try {
    const res = await fetch(`${base}/api/v1/assistant/chat`, {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-Forwarded-For": req.headers.get("x-forwarded-for") ?? "" },
      body: JSON.stringify(parsed.data),
      cache: "no-store",
      signal: AbortSignal.timeout(40000),
    });
    const json = await res.json().catch(() => null);
    if (!json) throw new Error("bad upstream");
    return NextResponse.json(json, { status: res.status, headers: { "Cache-Control": "no-store" } });
  } catch {
    return NextResponse.json({ error: { code: "unavailable", message: "The assistant is not available right now." } }, { status: 503 });
  }
}
