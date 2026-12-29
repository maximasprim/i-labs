import Link from "next/link";
import { adminFetch } from "@/lib/admin/api";
import { describeAction, formatDateTime, leadStatuses } from "@/lib/admin/format";
import { Badge, Unavailable } from "@/components/admin/ui";

type Dash = {
  published: { articles: number; projects: number; products: number };
  leadsByStatus?: Record<string, number>; newLast7Days?: number; unassignedNew?: number; overdueFollowUps?: number;
  upcomingConsultations?: number; avgFirstResponseHours?: number | null;
  recentActivity?: { actor: string; action: string; entity: string; entityId: string; createdAt: string }[];
};

const Stat = ({ label, value, href }: { label: string; value: React.ReactNode; href?: string }) => {
  const inner = <><p className="text-2xl font-semibold">{value}</p><p className="text-xs text-mist/60">{label}</p></>;
  const cls = "rounded-2xl border border-edge bg-navy/40 p-5";
  return href ? <Link href={href} className={`${cls} hover:border-signal`}>{inner}</Link> : <div className={cls}>{inner}</div>;
};

export default async function Dashboard() {
  const r = await adminFetch<Dash>("/dashboard");
  if (r.status !== "ok") return <Unavailable />;
  const d = r.data;
  return (
    <>
      <h1 className="font-display text-3xl font-semibold">Dashboard</h1>
      {d.leadsByStatus && (
        <section className="mt-8">
          <h2 className="font-display text-xl font-semibold">Leads</h2>
          <div className="mt-4 grid gap-4 sm:grid-cols-2 lg:grid-cols-5">
            <Stat label="New in the last 7 days" value={d.newLast7Days} href="/admin/leads?status=new" />
            <Stat label="New and unassigned" value={d.unassignedNew} href="/admin/leads?status=new&assigned=unassigned" />
            <Stat label="Overdue follow-ups" value={d.overdueFollowUps} href="/admin/leads?overdue=true" />
            <Stat label="Upcoming consultations" value={d.upcomingConsultations} href="/admin/consultations" />
            <Stat label="Average first response (30 days)" value={d.avgFirstResponseHours == null ? "No data" : `${d.avgFirstResponseHours.toFixed(1)} h`} />
          </div>
          <ul className="mt-5 flex flex-wrap gap-3">
            {leadStatuses.map((s) => (
              <li key={s}><Link href={`/admin/leads?status=${s}`} className="flex items-center gap-2 rounded-full border border-edge px-3 py-1 text-sm hover:border-signal"><Badge value={s} /> {d.leadsByStatus![s] ?? 0}</Link></li>
            ))}
          </ul>
        </section>
      )}
      <section className="mt-10">
        <h2 className="font-display text-xl font-semibold">Published on the website</h2>
        <div className="mt-4 grid gap-4 sm:grid-cols-3">
          <Stat label="Articles" value={d.published.articles} />
          <Stat label="Projects" value={d.published.projects} />
          <Stat label="Products" value={d.published.products} />
        </div>
      </section>
      {d.recentActivity && (
        <section className="mt-10">
          <h2 className="font-display text-xl font-semibold">Recent activity</h2>
          {d.recentActivity.length === 0 ? <p className="mt-3 text-sm text-mist/60">Nothing yet.</p> : (
            <ul className="mt-4 space-y-2 text-sm">
              {d.recentActivity.map((a, i) => (
                <li key={i} className="flex flex-wrap gap-x-3 border-b border-edge/40 pb-2">
                  <span className="text-mist/60">{formatDateTime(a.createdAt)}</span>
                  <span>{a.actor} {describeAction(a.action)}</span>
                  {a.entity === "lead" && a.entityId && <Link className="text-signal hover:underline" href={`/admin/leads/${a.entityId}`}>View</Link>}
                </li>
              ))}
            </ul>
          )}
        </section>
      )}
    </>
  );
}
