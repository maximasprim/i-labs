import Link from "next/link";
import { notFound } from "next/navigation";
import { portalFetch } from "@/lib/portal/api";
import { ApproveMilestone } from "@/components/portal/ApproveMilestone";
import { ProgressBar } from "@/components/portal/ProgressBar";
import { StatusBadge } from "@/components/portal/StatusBadge";
import { formatDate, formatWhen, milestoneStatusLabel, projectStatusLabel } from "@/lib/portal/format";
import { Invoices, type Invoice } from "@/components/portal/Invoices";
import { Collaboration } from "@/components/portal/Collaboration";
import type { ProjectDetail } from "@/lib/portal/types";

export const metadata = { title: "Project" };

export default async function ProjectPage(props: { params: Promise<{ id: string }> }) {
  const { id } = await props.params;
  const r = await portalFetch<ProjectDetail>(`/projects/${encodeURIComponent(id)}`);
  if (r.status === "notfound") notFound(); // another organization's project looks exactly like one that does not exist
  if (r.status !== "ok") return <p role="alert" className="text-mist/80">We could not load this project just now. Reload this page in a moment.</p>;
  const p = r.data;
  const inv = await portalFetch<Invoice[]>(`/projects/${p.id}/invoices`);
  return (
    <>
      <p className="text-sm"><Link className="underline" href="/portal">All projects</Link></p>
      <div className="mt-3 flex flex-wrap items-center gap-3">
        <h1 className="font-display text-3xl font-semibold">{p.name}</h1>
        <StatusBadge status={p.status} label={projectStatusLabel[p.status]} />
      </div>
      <p className="mt-1 text-sm text-mist/60">{p.organizationName}</p>
      {p.summary && <p className="mt-4 max-w-3xl whitespace-pre-line text-mist/80">{p.summary}</p>}
      <dl className="mt-5 grid gap-x-8 gap-y-1 text-sm sm:grid-cols-3">
        {p.startsOn && <div><dt className="text-mist/60">Started</dt><dd>{formatDate(p.startsOn)}</dd></div>}
        {p.targetDate && <div><dt className="text-mist/60">Target date</dt><dd>{formatDate(p.targetDate)}</dd></div>}
        {p.managerName && <div><dt className="text-mist/60">Your project manager</dt><dd>{p.managerName}</dd></div>}
      </dl>
      <div className="mt-6 max-w-md"><ProgressBar done={p.milestonesDone} total={p.milestonesTotal} /></div>

      <section aria-labelledby="ms-h" className="mt-12">
        <h2 id="ms-h" className="font-display text-2xl font-semibold">Milestones</h2>
        {p.milestones.length === 0 ? <p className="mt-4 text-mist/75">No milestones have been added yet.</p> : (
          <ol className="mt-5 space-y-4">
            {p.milestones.map((m) => (
              <li key={m.id} className="rounded-2xl border border-edge p-5">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <h3 className="font-display font-semibold">{m.title}</h3>
                  <StatusBadge status={m.status} label={milestoneStatusLabel[m.status]} />
                </div>
                {m.dueOn && <p className="mt-1 text-xs text-mist/70">Due {formatDate(m.dueOn)}</p>}
                {m.description && <p className="mt-2 whitespace-pre-line text-sm text-mist/80">{m.description}</p>}
                {m.status === "approved" && (
                  <p className="mt-3 text-sm text-mist/80">Approved by <strong>{m.approvedBy ?? "your team"}</strong>{m.approvedAt ? ` on ${formatWhen(m.approvedAt)}` : ""}.{m.approvalComment ? <> Comment: “{m.approvalComment}”</> : null}</p>
                )}
                {m.status === "awaiting_approval" && (
                  m.canApprove
                    ? <div className="mt-4"><ApproveMilestone milestoneId={m.id} title={m.title} /></div>
                    : <p className="mt-3 text-sm text-mist/70">An approver in your organization needs to approve this.</p>
                )}
              </li>
            ))}
          </ol>
        )}
      </section>

      <section aria-labelledby="up-h" className="mt-12">
        <h2 id="up-h" className="font-display text-2xl font-semibold">Progress updates</h2>
        {p.updates.length === 0 ? <p className="mt-4 text-mist/75">No updates have been shared yet.</p> : (
          <ul className="mt-5 space-y-4">
            {p.updates.map((u) => (
              <li key={u.id}>
                <article className="rounded-2xl border border-edge p-5">
                  <h3 className="font-display font-semibold">{u.title}</h3>
                  <p className="mt-1 text-xs text-mist/60">{formatWhen(u.publishedAt)}</p>
                  <p className="mt-3 whitespace-pre-line text-sm text-mist/80">{u.body}</p>
                </article>
              </li>
            ))}
          </ul>
        )}
      </section>

      <Collaboration project={p} />
      {inv.status === "ok" && Array.isArray(inv.data) && <Invoices invoices={inv.data} projectId={p.id} />}
    </>
  );
}
