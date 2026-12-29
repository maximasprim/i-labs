import { NextResponse } from "next/server";

export async function POST(req: Request) {
  const body = await req.text();
  if (body.length > 16_000) return NextResponse.json({ error: { code: "too_large", message: "That is too long." } }, { status: 413 });
  try {
    const res = await fetch(`${process.env.API_BASE_URL ?? "http://localhost:8080"}/api/v1/training/registrations`, {
      method: "POST", headers: { "Content-Type": "application/json", "X-Forwarded-For": req.headers.get("x-forwarded-for") ?? "" },
      body, cache: "no-store", signal: AbortSignal.timeout(15000),
    });
    return NextResponse.json(await res.json(), { status: res.status });
  } catch {
    return NextResponse.json({ error: { code: "unavailable", message: "We could not reach our servers. Please try again shortly." } }, { status: 503 });
  }
}
