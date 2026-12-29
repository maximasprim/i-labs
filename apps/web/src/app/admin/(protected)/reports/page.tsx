import type { Metadata } from "next";
import { adminFetch } from "@/lib/admin/api";
import { getServices } from "@/lib/siteContent";
import type { Service } from "@/data/services";
import { Forbidden, Unavailable, inputCls } from "@/components/admin/ui";

export const metadata: Metadata = { title: "Reports" };
export const dynamic = "force-dynamic";

type Row = { key: string; kind?: string; count: number };
type Report = {
  period: { from: string; to: string };
  totals: { leads: number; spam: number; won: number; lost: number };
  funnel: { stage: string; reached: number; fromPrevious: number | null; fromFirstStage: number | null }[];
  responseTime: { responded: number; averageHours: number | null; medianHours: number | null; within24Hours: number | null; waitingOver24Hours: number };
  serviceDemand: Row[]; sources: Row[]; priority: Row[]; weekly: { week: string; count: number }[];
};

const pct = (v: number | null) => (v === null ? "No data" : `${Math.round(v * 100)}%`);
const hours = (v: number | null) => (v === null ? "No data" : v < 1 ? `${Math.round(v * 60)} min` : `${v.toFixed(1)} h`);
const serviceName = (services: Service[], r: Row) => services.find((s) => s.slug === r.key)?.title ?? r.key.replace(/-/g, " ");
const sourceName = (k: string) => ({ website: "Website form", project_builder: "Project builder", assistant_brief: "Assistant brief", project_builder_consultation: "Project builder (consultation)", assistant_brief_consultation: "Assistant brief (consultation)" }[k] ?? k.replace(/_/g, " "));

function Bars({ rows, label }: { rows: { name: string; count: number; note?: string }[]; label: string }) {
  const max = Math.max(1, ...rows.map((r) => r.count));
  if (rows.length === 0) return <p className="mt-3 text-sm text-mist/60">Nothing in this period.</p>;
  return (
    <ul aria-label={label} className="mt-3 space-y-2">
      {rows.map((r) => (
        <li key={r.name} className="text-sm">
          <div className="flex justify-between gap-3"><span className="capitalize">{r.name}{r.note && <span className="text-xs text-mist/60"> · {r.note}</span>}</span><span className="text-mist/70">{r.count}</span></div>
          <div aria-hidden="true" className="mt-1 h-2 rounded bg-edge"><div className="h-2 rounded bg-signal" style={{ width: `${(r.count / max) * 100}%` }} /></div>
        </li>
      ))}
    </ul>
  );
}

export default async function Reports(props: { searchParams: Promise<{ from?: string; to?: string }> }) {
  const searchParams = await props.searchParams;
  const services = await getServices();
  const r = await adminFetch<Report>("/reports", { from: searchParams.from, to: searchParams.to });
  if (r.status === "forbidden") return <Forbidden />;
  if (r.status === "invalid") return <p role="alert" className="text-danger">{r.message}</p>;
  if (r.status !== "ok") return <Unavailable />;
  const d = r.data;
  const card = (label: string, value: React.ReactNode) => <div className="rounded-2xl border border-edge bg-navy/40 p-5"><p className="text-2xl font-semibold">{value}</p><p className="text-xs text-mist/60">{label}</p></div>;

  return (
    <>
      <h1 className="font-display text-3xl font-semibold">Reports</h1>
      <form method="get" role="search" className="mt-6 flex flex-wrap items-end gap-3">
        <div className="text-sm"><label htmlFor="from">From</label><input id="from" name="from" type="date" defaultValue={d.period.from} className={inputCls} /></div>
        <div className="text-sm"><label htmlFor="to">To</label><input id="to" name="to" type="date" defaultValue={d.period.to} className={inputCls} /></div>
        <button className="rounded-full bg-signal px-5 py-2 text-sm font-medium text-ink hover:bg-white">Apply</button>
      </form>
      <p className="mt-2 text-xs text-mist/60">Leads received between {d.period.from} and {d.period.to}. Spam is left out of every figure except the total.</p>

      <section className="mt-8 grid gap-4 sm:grid-cols-2 lg:grid-cols-4" aria-label="Totals">
        {card("Leads received", d.totals.leads)}{card("Won", d.totals.won)}{card("Lost", d.totals.lost)}{card("Marked as spam", d.totals.spam)}
      </section>

      <section className="mt-10">
        <h2 className="font-display text-xl font-semibold">Conversion funnel</h2>
        <p className="mt-1 text-xs text-mist/60">Counts leads that ever reached each stage, so a lead won straight from New still counts at every earlier stage.</p>
        {d.funnel[0].reached === 0 ? <p className="mt-3 text-sm text-mist/60">Nothing in this period.</p> : (
          <div className="mt-4 overflow-x-auto">
            <table className="w-full min-w-[520px] text-left text-sm">
              <caption className="sr-only">Conversion funnel</caption>
              <thead className="text-xs text-mist/60"><tr><th className="py-2 pr-4">Stage</th><th className="pr-4">Leads</th><th className="pr-4">From the previous stage</th><th>Of all new leads</th></tr></thead>
              <tbody>{d.funnel.map((s) => (
                <tr key={s.stage} className="border-t border-edge/50"><td className="py-2 pr-4 capitalize">{s.stage}</td><td className="pr-4">{s.reached}</td><td className="pr-4 text-mist/70">{s.fromPrevious === null ? "" : pct(s.fromPrevious)}</td><td className="text-mist/70">{pct(s.fromFirstStage)}</td></tr>
              ))}</tbody>
            </table>
          </div>
        )}
      </section>

      <section className="mt-10">
        <h2 className="font-display text-xl font-semibold">Response time</h2>
        <div className="mt-4 grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          {card("Average first response", hours(d.responseTime.averageHours))}{card("Median first response", hours(d.responseTime.medianHours))}
          {card("Answered within 24 hours", pct(d.responseTime.within24Hours))}{card("Waiting more than 24 hours", d.responseTime.waitingOver24Hours)}
        </div>
      </section>

      <div className="mt-10 grid gap-10 lg:grid-cols-2">
        <section><h2 className="font-display text-xl font-semibold">What people ask for</h2><Bars label="Service demand" rows={d.serviceDemand.map((x) => ({ name: x.key === "not chosen" ? "Not chosen" : serviceName(services, x), count: x.count, note: x.kind }))} /></section>
        <section><h2 className="font-display text-xl font-semibold">Where leads come from</h2><Bars label="Sources" rows={d.sources.map((x) => ({ name: sourceName(x.key), count: x.count }))} /></section>
        <section><h2 className="font-display text-xl font-semibold">Priority</h2><Bars label="Priority" rows={d.priority.map((x) => ({ name: x.key, count: x.count, note: x.kind === "overridden" ? "set by staff" : undefined }))} /></section>
        <section><h2 className="font-display text-xl font-semibold">Leads per week</h2><Bars label="Weekly volume" rows={d.weekly.map((x) => ({ name: `Week of ${x.week}`, count: x.count }))} /></section>
      </div>
    </>
  );
}
