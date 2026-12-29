import Link from "next/link";
import { notFound } from "next/navigation";
import type { Metadata } from "next";
import { adminFetch } from "@/lib/admin/api";
import { describeAction, formatDateTime, sourceLabel } from "@/lib/admin/format";
import { getServices } from "@/lib/siteContent";
import { humanize } from "@/lib/format";
import { Badge, Forbidden, Unavailable } from "@/components/admin/ui";
import { DeleteLead } from "@/components/admin/DeleteLead";
import { LeadControls, NoteForm } from "@/components/admin/LeadControls";
import { PriorityPanel, type Scoring } from "@/components/admin/PriorityPanel";
import { InsightsPanel } from "@/components/admin/InsightsPanel";
import { LeadAttachments, type Attachment } from "@/components/admin/LeadAttachments";

export const metadata: Metadata = { title: "Lead" };
export const dynamic = "force-dynamic";

type Detail = {
  id: string; reference: string; fullName: string; email: string; organization: string; country: string; serviceSlug: string; status: string; source: string;
  assignedTo: string | null; assignedName: string; followUpAt: string | null; firstResponseAt: string | null; createdAt: string;
  description: string; budgetRange: string; timeline: string; contactMethod: string;
  notes: { id: string; author: string; body: string; createdAt: string }[];
  brief: { category: string; requirementsMd: string; requestConsultation: boolean } | null;
  activity: { actor: string; action: string; createdAt: string }[];
  scoring: Scoring | null; complexity: string;
  attachments: Attachment[];
};
type Staff = { id: string; name: string }[];

// Everything a visitor typed is shown as plain text (React escapes it). Never render it as HTML or Markdown.
const Text = ({ children }: { children: string }) => <p className="whitespace-pre-wrap break-words text-mist/85">{children}</p>;

export default async function LeadPage(props: { params: Promise<{ id: string }> }) {
  const params = await props.params;
  const services = await getServices();
  const [r, staff, me] = await Promise.all([adminFetch<Detail>(`/leads/${params.id}`), adminFetch<Staff>("/staff"), adminFetch<{ id: string; role: string }>("/me")]);
  if (r.status === "notfound") notFound();
  if (r.status === "forbidden") return <Forbidden />;
  if (r.status !== "ok" || staff.status !== "ok" || me.status !== "ok") return <Unavailable />;
  const l = r.data;
  const row = (k: string, v: string) => v ? <div><dt className="text-xs text-mist/60">{k}</dt><dd className="break-words">{v}</dd></div> : null;

  return (
    <>
      <p className="text-sm"><Link href="/admin/leads" className="text-signal hover:underline">All leads</Link></p>
      <div className="mt-3 flex flex-wrap items-center gap-3">
        <h1 className="font-display text-3xl font-semibold">{l.fullName}</h1><Badge value={l.status} />
        {l.brief?.requestConsultation && <span className="text-sm text-signal">Consultation requested</span>}
      </div>
      <p className="mt-1 text-sm text-mist/60">{l.reference} · received {formatDateTime(l.createdAt)}{l.firstResponseAt && ` · first response ${formatDateTime(l.firstResponseAt)}`}</p>

      <section aria-label="Manage lead" className="mt-8 rounded-2xl border border-edge bg-navy/40 p-5">
        <LeadControls lead={l} staff={staff.data} meId={me.data.id} role={me.data.role} />
      </section>

      <div className="mt-8 grid gap-8 lg:grid-cols-[2fr_1fr]">
        <div className="space-y-8">
          <section><h2 className="font-display text-xl font-semibold">Message</h2><div className="mt-3"><Text>{l.description}</Text></div></section>
          {l.brief && <section><h2 className="font-display text-xl font-semibold">Project builder brief</h2><pre className="mt-3 max-h-96 overflow-auto whitespace-pre-wrap break-words rounded-xl bg-navy p-4 text-sm text-mist/85">{l.brief.requirementsMd}</pre></section>}
          {l.attachments.length > 0 && (
            <section aria-label="Attached files">
              <h2 className="font-display text-xl font-semibold">Attached files</h2>
              <p className="mt-1 text-xs text-mist/60">Sent by the visitor. Downloads are recorded in the activity list. Open files with care: they come from outside.</p>
              <LeadAttachments attachments={l.attachments} role={me.data.role} />
            </section>
          )}
          <section>
            <h2 className="font-display text-xl font-semibold">Internal notes</h2>
            <div className="mt-3"><NoteForm leadId={l.id} /></div>
            {l.notes.length === 0 ? <p className="mt-4 text-sm text-mist/60">No notes yet.</p> : (
              <ul className="mt-4 space-y-4">{l.notes.map((n) => <li key={n.id} className="border-l-2 border-edge pl-4"><p className="text-xs text-mist/60">{n.author} · {formatDateTime(n.createdAt)}</p><Text>{n.body}</Text></li>)}</ul>
            )}
          </section>
        </div>
        <aside className="space-y-8">
          {l.scoring && <PriorityPanel leadId={l.id} scoring={l.scoring} />}
          <InsightsPanel leadId={l.id} />
          <section><h2 className="font-display text-xl font-semibold">Details</h2>
            <dl className="mt-3 space-y-3 text-sm">
              {row("Email", l.email)}{row("Organization", l.organization)}{row("Country", l.country)}
              {row("Service", l.serviceSlug ? (services.find((s) => s.slug === l.serviceSlug)?.title ?? humanize(l.serviceSlug)) : "")}{row("Budget range", l.budgetRange)}{row("Timeline", l.timeline)}
              {row("Preferred contact", l.contactMethod)}{row("Source", sourceLabel(l.source))}{row("Assigned to", l.assignedName)}{row("Follow up", l.followUpAt ? formatDateTime(l.followUpAt) : "")}
            </dl>
          </section>
          <section><h2 className="font-display text-xl font-semibold">Activity</h2>
            {l.activity.length === 0 ? <p className="mt-3 text-sm text-mist/60">No changes yet.</p> : (
              <ul className="mt-3 space-y-2 text-xs text-mist/70">{l.activity.map((a, i) => <li key={i}>{formatDateTime(a.createdAt)}<br />{a.actor} {describeAction(a.action)}</li>)}</ul>
            )}
          </section>
        </aside>
      </div>
      <DeleteLead id={l.id} role={me.data.role} />
    </>
  );
}
