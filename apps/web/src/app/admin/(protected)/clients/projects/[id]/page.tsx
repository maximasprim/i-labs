import Link from "next/link";
import { notFound } from "next/navigation";
import type { Metadata } from "next";
import { adminFetch } from "@/lib/admin/api";
import { Forbidden, Unavailable } from "@/components/admin/ui";
import { ProjectEditor } from "@/components/admin/clients/ProjectForms";
import { MilestonesEditor } from "@/components/admin/clients/MilestonesEditor";
import { UpdatesEditor } from "@/components/admin/clients/UpdatesEditor";
import { CollaborationEditor } from "@/components/admin/clients/CollaborationEditor";
import { InvoicesAdmin } from "@/components/admin/clients/InvoicesAdmin";
import type { Invoice } from "@/components/portal/Invoices";
import { ProgressBar } from "@/components/portal/ProgressBar";
import type { Manager, StaffProjectDetail } from "@/lib/admin/clients";

export const metadata: Metadata = { title: "Client project" };
export const dynamic = "force-dynamic";

export default async function ClientProject(props: { params: Promise<{ id: string }> }) {
  const { id } = await props.params;
  const [project, managers] = await Promise.all([adminFetch<StaffProjectDetail>(`/portal/projects/${encodeURIComponent(id)}`), adminFetch<Manager[]>("/portal/managers")]);
  if (project.status === "notfound") notFound();
  if (project.status === "forbidden") return <Forbidden />;
  if (project.status !== "ok" || managers.status !== "ok") return <Unavailable />;
  const p = project.data;
  const inv = await adminFetch<Invoice[]>(`/portal/projects/${p.id}/invoices`); // refused for project managers
  return (
    <div className="max-w-4xl space-y-14">
      <div>
        <p className="text-sm"><Link className="underline" href={`/admin/clients/${p.organizationId}`}>{p.organizationName}</Link></p>
        <h1 className="mt-2 font-display text-3xl font-semibold">{p.name}</h1>
        <div className="mt-4 max-w-md"><ProgressBar done={p.milestonesDone} total={p.milestonesTotal} /></div>
      </div>
      <section aria-labelledby="details-h"><h2 id="details-h" className="font-display text-2xl font-semibold">Details</h2><div className="mt-4 max-w-xl"><ProjectEditor project={p} managers={managers.data} /></div></section>
      <section aria-labelledby="ms-h"><h2 id="ms-h" className="font-display text-2xl font-semibold">Milestones</h2><div className="mt-4"><MilestonesEditor projectId={p.id} milestones={p.milestones} /></div></section>
      <section aria-labelledby="up-h"><h2 id="up-h" className="font-display text-2xl font-semibold">Progress updates</h2><div className="mt-4"><UpdatesEditor projectId={p.id} updates={p.updates} /></div></section>
      <CollaborationEditor project={p} />
      {inv.status === "ok" && Array.isArray(inv.data) && <InvoicesAdmin invoices={inv.data} projectId={p.id} />}
    </div>
  );
}
