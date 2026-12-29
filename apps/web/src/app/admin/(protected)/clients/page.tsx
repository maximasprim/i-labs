import Link from "next/link";
import type { Metadata } from "next";
import { adminFetch } from "@/lib/admin/api";
import { Forbidden, Unavailable, inputCls } from "@/components/admin/ui";
import { OrgCreateForm } from "@/components/admin/clients/OrgForms";
import type { Org } from "@/lib/admin/clients";

export const metadata: Metadata = { title: "Clients" };
export const dynamic = "force-dynamic";

export default async function Clients(props: { searchParams: Promise<{ q?: string; status?: string; page?: string }> }) {
  const sp = await props.searchParams;
  const page = Math.max(1, Number(sp.page) || 1);
  const r = await adminFetch<Org[]>("/portal/organizations", { q: sp.q, status: sp.status, page: String(page), pageSize: "20" });
  if (r.status === "forbidden") return <Forbidden />;
  if (r.status !== "ok") return <Unavailable />;
  const total = r.meta?.total ?? r.data.length;
  const pages = Math.max(1, Math.ceil(total / 20));
  const qs = (p: number) => { const u = new URLSearchParams(); if (sp.q) u.set("q", sp.q); if (sp.status) u.set("status", sp.status); u.set("page", String(p)); return `?${u}`; };
  return (
    <div className="space-y-10">
      <div>
        <h1 className="font-display text-3xl font-semibold">Clients</h1>
        <p className="mt-2 max-w-2xl text-mist/75">Organizations you run projects for. Each one has members who sign in to the client portal and see only their own organization&apos;s projects.</p>
      </div>
      <section aria-labelledby="new-org"><h2 id="new-org" className="sr-only">Add an organization</h2><OrgCreateForm /></section>
      <section aria-labelledby="orgs">
        <h2 id="orgs" className="font-display text-xl font-semibold">Organizations ({total})</h2>
        <form method="get" className="mt-4 flex flex-wrap items-end gap-3">
          <div className="text-sm"><label htmlFor="q">Search by name</label><input id="q" name="q" defaultValue={sp.q ?? ""} className={inputCls} /></div>
          <div className="text-sm"><label htmlFor="status">Status</label><select id="status" name="status" defaultValue={sp.status ?? ""} className={inputCls}><option value="">All</option><option value="active">Active</option><option value="archived">Archived</option></select></div>
          <button className="rounded-full border border-edge px-5 py-2 text-sm hover:border-signal">Filter</button>
        </form>
        {r.data.length === 0 ? <p className="mt-6 text-mist/75">{sp.q || sp.status ? "No organizations match." : "No organizations yet. Add the first one above."}</p> : (
          <div className="mt-6 overflow-x-auto">
            <table className="w-full text-left text-sm">
              <caption className="sr-only">Client organizations</caption>
              <thead><tr className="border-b border-edge text-mist/70"><th scope="col" className="py-2 pr-4 font-medium">Organization</th><th scope="col" className="py-2 pr-4 font-medium">Status</th><th scope="col" className="py-2 pr-4 font-medium">Members</th><th scope="col" className="py-2 pr-4 font-medium">Projects</th></tr></thead>
              <tbody>
                {r.data.map((o) => (
                  <tr key={o.id} className="border-b border-edge/50">
                    <th scope="row" className="py-2 pr-4 font-medium"><Link className="underline underline-offset-2 hover:no-underline" href={`/admin/clients/${o.id}`}>{o.name}</Link></th>
                    <td className="py-2 pr-4">{o.status === "active" ? "Active" : <span className="text-mist/60">Archived</span>}</td>
                    <td className="py-2 pr-4">{o.memberCount}</td>
                    <td className="py-2 pr-4">{o.projectCount}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        {pages > 1 && (
          <nav aria-label="Pages" className="mt-6 flex items-center gap-4 text-sm">
            {page > 1 && <Link className="underline" href={qs(page - 1)}>Previous</Link>}
            <span className="text-mist/70">Page {page} of {pages}</span>
            {page < pages && <Link className="underline" href={qs(page + 1)}>Next</Link>}
          </nav>
        )}
      </section>
    </div>
  );
}
