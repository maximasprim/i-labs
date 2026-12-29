import type { Metadata } from "next";
import { adminFetch } from "@/lib/admin/api";
import { Forbidden, Unavailable } from "@/components/admin/ui";
import { ScoringForm, type ScoringConfig } from "@/components/admin/ScoringForm";

export const metadata: Metadata = { title: "Lead scoring" };
export const dynamic = "force-dynamic";

export default async function ScoringPage() {
  const r = await adminFetch<{ config: ScoringConfig; defaults: ScoringConfig }>("/scoring");
  if (r.status === "forbidden") return <Forbidden />;
  if (r.status !== "ok") return <Unavailable />;
  return (
    <div className="max-w-3xl">
      <h1 className="font-display text-3xl font-semibold">Lead scoring</h1>
      <p className="mt-3 text-mist/75">Decide what makes a lead a priority. Scores add up to at most 100, and each lead page shows exactly how its score was calculated. Staff can always override a priority with a reason.</p>
      <div className="mt-6 grid gap-4 rounded-2xl border border-edge bg-navy/40 p-5 text-sm sm:grid-cols-2">
        <div><h2 className="font-medium text-signal">Used</h2><p className="mt-1 text-mist/75">Consultation request, budget and timeline the visitor chose, how detailed the message is, whether they completed the project builder, whether they chose a service, whether an organization was named, and a preference for a call or WhatsApp.</p></div>
        <div><h2 className="font-medium text-signal">Never used</h2><p className="mt-1 text-mist/75">Name, email address or its domain, country, the organization&apos;s name, or anything else about who the person is. This keeps ranking fair and focused on the request.</p></div>
      </div>
      <p className="mt-6 text-xs text-mist/60">Saving rescored every existing lead straight away. Changes are recorded in the audit log.</p>
      <div className="mt-6"><ScoringForm initial={r.data.config} defaults={r.data.defaults} /></div>
    </div>
  );
}
