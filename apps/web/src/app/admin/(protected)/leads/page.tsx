import Link from "next/link";
import type { Metadata } from "next";
import { adminFetch } from "@/lib/admin/api";
import { formatDateTime, isConsultation, leadStatuses, sourceLabel } from "@/lib/admin/format";
import { getServices } from "@/lib/siteContent";
import { humanize } from "@/lib/format";
import { Badge, Forbidden, Unavailable, inputCls } from "@/components/admin/ui";
import { Pagination } from "@/components/Pagination";

export const metadata: Metadata = { title: "Leads" };
export const dynamic = "force-dynamic";

type Lead = { priority: string; priorityScore: number | null; overridden: boolean; id: string; reference: string; fullName: string; email: string; organization: string; serviceSlug: string; status: string; source: string; assignedName: string; followUpAt: string | null; createdAt: string };
type Q = { priority?: string; sort?: string; q?: string; status?: string; service?: string; assigned?: string; from?: string; to?: string; overdue?: string; page?: string };

export default async function Leads(props: { searchParams: Promise<Q> }) {
  const searchParams = await props.searchParams;
  const services = await getServices();
  const params: Q = { priority: searchParams.priority, sort: searchParams.sort, q: searchParams.q?.slice(0, 100), status: searchParams.status, service: searchParams.service, assigned: searchParams.assigned, from: searchParams.from, to: searchParams.to, overdue: searchParams.overdue, page: searchParams.page };
  const [r, me] = await Promise.all([adminFetch<Lead[]>("/leads", params as Record<string, string | undefined>), adminFetch<{ role: string }>("/me")]);
  if (r.status === "forbidden") return <Forbidden />;
  if (r.status === "invalid") return <p role="alert" className="text-danger">{r.message}</p>;
  if (r.status !== "ok") return <Unavailable />;

  const qs = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) if (v && k !== "page") qs.set(k, v);
  const canExport = me.status === "ok" && ["owner", "admin"].includes(me.data.role);
  const active = Object.entries(params).some(([k, v]) => v && k !== "page");

  return (
    <>
      <div className="flex flex-wrap items-end justify-between gap-3">
        <h1 className="font-display text-3xl font-semibold">Leads</h1>
        {canExport && <a href={`/api/admin/leads/export.csv${qs.toString() ? `?${qs}` : ""}`} className="rounded-full border border-edge px-4 py-2 text-sm hover:border-signal">Export CSV</a>}
      </div>
      <form method="get" role="search" className="mt-6 grid gap-3 rounded-2xl border border-edge bg-navy/40 p-4 sm:grid-cols-3 lg:grid-cols-6">
        <div className="text-sm lg:col-span-2"><label htmlFor="q">Search</label><input id="q" name="q" defaultValue={params.q} placeholder="Name, email, company or reference" maxLength={100} className={inputCls} /></div>
        <div className="text-sm"><label htmlFor="status">Status</label><select id="status" name="status" defaultValue={params.status ?? ""} className={inputCls}><option value="">All</option>{leadStatuses.map((s) => <option key={s}>{s}</option>)}</select></div>
        <div className="text-sm"><label htmlFor="service">Service</label><select id="service" name="service" defaultValue={params.service ?? ""} className={inputCls}><option value="">All</option>{services.map((s) => <option key={s.slug} value={s.slug}>{s.title}</option>)}</select></div>
        <div className="text-sm"><label htmlFor="priority">Priority</label><select id="priority" name="priority" defaultValue={params.priority ?? ""} className={inputCls}><option value="">Any</option><option value="high">High</option><option value="medium">Medium</option><option value="low">Low</option></select></div>
        <label className="flex items-end gap-2 pb-2 text-sm"><input type="checkbox" name="sort" value="priority" defaultChecked={params.sort === "priority"} /> Most promising first</label>
        <div className="text-sm"><label htmlFor="assigned">Assigned</label><select id="assigned" name="assigned" defaultValue={params.assigned ?? ""} className={inputCls}><option value="">Anyone</option><option value="me">Me</option><option value="unassigned">Unassigned</option></select></div>
        <div className="text-sm"><label htmlFor="from">From</label><input id="from" name="from" type="date" defaultValue={params.from} className={inputCls} /></div>
        <div className="text-sm"><label htmlFor="to">To</label><input id="to" name="to" type="date" defaultValue={params.to} className={inputCls} /></div>
        <label className="flex items-end gap-2 pb-2 text-sm"><input type="checkbox" name="overdue" value="true" defaultChecked={params.overdue === "true"} /> Overdue follow-up</label>
        <div className="flex items-end gap-3"><button className="rounded-full bg-signal px-5 py-2 text-sm font-medium text-ink hover:bg-white">Apply</button>{active && <Link href="/admin/leads" className="pb-2 text-sm text-mist/70 hover:text-white">Clear</Link>}</div>
      </form>

      {r.data.length === 0 ? (
        <p role="status" className="mt-8 rounded-2xl border border-dashed border-edge p-10 text-center text-sm text-mist/70">{active ? "No leads match those filters." : "No leads yet. Inquiries from the website will appear here."}</p>
      ) : (
        <div className="mt-6 overflow-x-auto">
          <table className="w-full min-w-[820px] text-left text-sm">
            <caption className="sr-only">Leads</caption>
            <thead className="text-xs text-mist/60"><tr><th className="py-2 pr-4">Received</th><th className="pr-4">Contact</th><th className="pr-4">Service</th><th className="pr-4">Priority</th><th className="pr-4">Status</th><th className="pr-4">Assigned</th><th>Follow up</th></tr></thead>
            <tbody>
              {r.data.map((l) => (
                <tr key={l.id} className="border-t border-edge/50 align-top">
                  <td className="py-3 pr-4 text-mist/70">{formatDateTime(l.createdAt)}<br /><span className="text-xs">{l.reference}</span></td>
                  <td className="pr-4"><Link href={`/admin/leads/${l.id}`} className="font-medium text-signal hover:underline">{l.fullName}</Link><br /><span className="text-xs text-mist/60">{l.email}{l.organization && ` · ${l.organization}`}</span></td>
                  <td className="pr-4 text-mist/70">{l.serviceSlug ? (services.find((s) => s.slug === l.serviceSlug)?.title ?? humanize(l.serviceSlug)) : (l.source === "website" ? "Not chosen" : sourceLabel(l.source))}</td>
                  <td className="pr-4">{l.priority ? <><Badge value={l.priority} />{l.overridden && <span className="ml-1 text-xs text-mist/60" title="Priority set by staff">*</span>}<span className="mt-1 block text-xs text-mist/60">{l.priorityScore === null ? "" : `Score ${l.priorityScore}`}</span></> : <span className="text-xs text-mist/70">Not scored</span>}</td>
                  <td className="pr-4"><Badge value={l.status} />{isConsultation(l.source) && <span className="mt-1 block text-xs text-signal">Consultation</span>}{l.source.startsWith("assistant_brief") && <span className="mt-1 block text-xs text-mist/60">via assistant</span>}</td>
                  <td className="pr-4 text-mist/70">{l.assignedName || "Unassigned"}</td>
                  <td className="text-mist/70">{l.followUpAt ? formatDateTime(l.followUpAt) : ""}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {r.meta && <Pagination meta={r.meta} basePath="/admin/leads" params={params} />}
    </>
  );
}
