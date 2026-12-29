import type { Metadata } from "next";
import { adminFetch } from "@/lib/admin/api";
import { Forbidden, Unavailable } from "@/components/admin/ui";
import { CareersForm, type Role } from "./CareersForm";

export const metadata: Metadata = { title: "Careers" };
export const dynamic = "force-dynamic";

export default async function CareersAdmin() {
  const r = await adminFetch<{ roles: Role[] | null }>("/settings/careers");
  if (r.status === "forbidden") return <Forbidden />;
  if (r.status !== "ok") return <Unavailable />;
  return <CareersForm roles={r.data.roles ?? []} />;
}
