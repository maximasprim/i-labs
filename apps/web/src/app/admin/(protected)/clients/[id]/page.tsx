import Link from "next/link";
import { notFound } from "next/navigation";
import type { Metadata } from "next";
import { adminFetch } from "@/lib/admin/api";
import { Forbidden, Unavailable } from "@/components/admin/ui";
import { OrgEditForm } from "@/components/admin/clients/OrgForms";
import { InvitationList, InviteForm, MembersTable } from "@/components/admin/clients/MembersPanel";
import { NewProjectForm } from "@/components/admin/clients/ProjectForms";
import { StatusBadge } from "@/components/portal/StatusBadge";
import { formatDate, projectStatusLabel } from "@/lib/portal/format";
import type { Manager, OrgDetail, StaffProject } from "@/lib/admin/clients";

export const metadata: Metadata = { title: "Client organization" };
export const dynamic = "force-dynamic";

export default async function ClientOrg(props: { params: Promise<{ id: string }> }) {
  const { id } = await props.params;
  const [org, projects, managers] = await Promise.all([
    adminFetch<OrgDetail>(`/portal/organizations/${encodeURIComponent(id)}`),
    adminFetch<StaffProject[]>("/portal/projects", { organizationId: id, pageSize: "100" }),
    adminFetch<Manager[]>("/portal/managers"),
  ]);
  if (org.status === "notfound") notFound();
  if (org.status === "forbidden") return <Forbidden />;
  if (org.status !== "ok" || projects.status !== "ok" || managers.status !== "ok") return <Unavailable />;
  const o = org.data;
  const archived = o.status === "archived";
  return (
    <div className="max-w-4xl space-y-14">
      <div>
        <p className="text-sm"><Link className="underline" href="/admin/clients">All clients</Link></p>
        <h1 className="mt-2 font-display text-3xl font-semibold">{o.name}</h1>
        <p className="mt-1 text-sm text-mist/70">{archived ? "Archived: members cannot see their projects." : "Active"} · {o.memberCount} member{o.memberCount === 1 ? "" : "s"} · {o.projectCount} project{o.projectCount === 1 ? "" : "s"}</p>
      </div>

      <section aria-labelledby="projects-h">
        <h2 id="projects-h" className="font-display text-2xl font-semibold">Projects</h2>
        {projects.data.length === 0 ? <p className="mt-4 text-mist/75">No projects yet.</p> : (
          <ul className="mt-4 divide-y divide-edge/60 rounded-xl border border-edge">
            {projects.data.map((p) => (
              <li key={p.id} className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
                <div>
                  <Link className="font-medium underline underline-offset-2 hover:no-underline" href={`/admin/clients/projects/${p.id}`}>{p.name}</Link>
                  <p className="text-xs text-mist/60">{p.milestonesDone} of {p.milestonesTotal} milestones complete{p.targetDate ? ` · target ${formatDate(p.targetDate)}` : ""}{p.managerName ? ` · ${p.managerName}` : ""}</p>
                </div>
                <StatusBadge status={p.status} label={projectStatusLabel[p.status]} />
              </li>
            ))}
          </ul>
        )}
        <details className="mt-6 rounded-xl border border-edge p-4">
          <summary className="cursor-pointer text-sm font-medium">Add a project</summary>
          <div className="mt-4"><NewProjectForm orgId={o.id} managers={managers.data} disabled={archived} /></div>
        </details>
      </section>

      <section aria-labelledby="people-h" className="space-y-6">
        <h2 id="people-h" className="font-display text-2xl font-semibold">People</h2>
        <InviteForm orgId={o.id} disabled={archived} />
        <div><h3 className="mb-2 font-display font-semibold">Waiting to join</h3><InvitationList invitations={o.invitations} /></div>
        <div><h3 className="mb-2 font-display font-semibold">Members</h3><MembersTable members={o.members} /></div>
      </section>

      <section aria-labelledby="org-h">
        <h2 id="org-h" className="font-display text-2xl font-semibold">Organization settings</h2>
        <div className="mt-4 max-w-xl"><OrgEditForm org={o} /></div>
      </section>
    </div>
  );
}
