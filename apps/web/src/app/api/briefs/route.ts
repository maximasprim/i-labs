import { NextResponse } from "next/server";
import { briefSchema } from "@/lib/briefSchema";
import { buildRequirements } from "@/lib/brief";

// Server-side proxy. The requirements document is regenerated here from validated fields,
// so the text stored with the lead never comes from the browser.
export async function POST(req: Request) {
  let body: unknown;
  try {
    body = await req.json();
  } catch {
    return NextResponse.json({ error: { code: "invalid_json", message: "The request could not be read." } }, { status: 400 });
  }
  const parsed = briefSchema.safeParse(body);
  if (!parsed.success) {
    const fields: Record<string, string> = {};
    for (const i of parsed.error.issues) fields[String(i.path[0])] = i.message;
    return NextResponse.json({ error: { code: "validation_failed", message: "Some fields need attention.", fields } }, { status: 422 });
  }
  const payload = { ...parsed.data, requirementsMd: buildRequirements(parsed.data) };
  const base = process.env.API_BASE_URL ?? "http://localhost:8080";
  try {
    const res = await fetch(`${base}/api/v1/briefs`, {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-Forwarded-For": req.headers.get("x-forwarded-for") ?? "" },
      body: JSON.stringify(payload),
      signal: AbortSignal.timeout(8000),
    });
    return NextResponse.json(await res.json(), { status: res.status });
  } catch {
    return NextResponse.json({ error: { code: "upstream_unavailable", message: "We could not reach our servers. Please try again shortly." } }, { status: 503 });
  }
}
