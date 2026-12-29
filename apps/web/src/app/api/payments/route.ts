import { NextResponse } from "next/server";

export async function POST(req: Request) {
  const body = await req.text();
  if (body.length > 4_000) return NextResponse.json({ error: { message: "That is too long." } }, { status: 413 });
  try {
    const res = await fetch(`${process.env.API_BASE_URL ?? "http://localhost:8080"}/api/v1/payments`, {
      method: "POST", headers: { "Content-Type": "application/json", "X-Forwarded-For": req.headers.get("x-forwarded-for") ?? "" },
      body, cache: "no-store", signal: AbortSignal.timeout(45000),
    });
    return NextResponse.json(await res.json(), { status: res.status });
  } catch {
    return NextResponse.json({ error: { message: "We could not reach our servers. Check your phone before trying again." } }, { status: 503 });
  }
}
