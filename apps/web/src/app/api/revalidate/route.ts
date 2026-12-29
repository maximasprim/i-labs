import { timingSafeEqual } from "node:crypto";
import { revalidateTag } from "next/cache";
import { NextResponse } from "next/server";

// Called by the admin dashboard after publishing so changes appear immediately instead of within a minute.
export async function POST(req: Request) {
  const secret = process.env.REVALIDATE_SECRET;
  if (!secret) return NextResponse.json({ error: "revalidation is not configured" }, { status: 501 });
  const given = req.headers.get("x-revalidate-secret") ?? "";
  const a = new Uint8Array(Buffer.from(given)), b = new Uint8Array(Buffer.from(secret));
  if (a.length !== b.length || !timingSafeEqual(a, b)) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  revalidateTag("content");
  return NextResponse.json({ revalidated: true });
}
