import type { Metadata } from "next";
import { adminFetch } from "@/lib/admin/api";
import { Forbidden, Unavailable } from "@/components/admin/ui";
import { AvailabilityForm } from "@/components/admin/AvailabilityForm";
import type { AvailabilityConfig } from "@/lib/admin/availability";

export const metadata: Metadata = { title: "Availability" };
export const dynamic = "force-dynamic";

export default async function Availability() {
  const r = await adminFetch<{ config: AvailabilityConfig }>("/consultations/availability");
  if (r.status === "forbidden") return <Forbidden />;
  if (r.status !== "ok") return <Unavailable />;
  return (
    <div className="max-w-3xl">
      <h1 className="font-display text-3xl font-semibold">Consultation availability</h1>
      <p className="mt-3 text-mist/75">Choose when visitors can book. Every request holds its time, appears under Consultations, and becomes a lead. Nothing is confirmed until you confirm it.</p>
      <div className="mt-8"><AvailabilityForm initial={r.data.config} /></div>
    </div>
  );
}
