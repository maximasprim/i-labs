import Link from "next/link";
import { adminFetch } from "@/lib/admin/api";
import { describeAction, formatDateTime, leadStatuses } from "@/lib/admin/format";
import { humanize } from "@/lib/format";
import { Badge, Unavailable } from "@/components/admin/ui";
import { getServices } from "@/lib/siteContent";
import { BarList, Donut, TrendChart, type Slice } from "@/components/admin/Charts";

type Dash = {
  published: { articles: number; projects: number; products: number };
  leadsByStatus?: Record<string, number>; newLast7Days?: number; unassignedNew?: number; overdueFollowUps?: number;
  upcomingConsultations?: number; avgFirstResponseHours?: number | null;
  recentActivity?: { actor: string; action: string; entity: string; entityId: string; createdAt: string }[];
};
type Report = {
  period: { from: string; to: string };
  funnel: { stage: string; reached: number; fromFirstStage: number | null }[];
  serviceDemand: { key: string; count: number }[]; sources: { key: string; count: number }[]; weekly: { week: string; count: number }[];
};
type Lead = { id: string; fullName: string; organization: string; serviceSlug: string; priority: string; assignedName: string; createdAt: string };

const open = ["new", "contacted", "qualified", "proposal"] as const;
const stageColour: Record<string, Slice["colour"]> = { new: "signal", contacted: "volt", qualified: "success", proposal: "warning", won: "success", lost: "danger", spam: "muted" };
const sliceColours: Slice["colour"][] = ["signal", "volt", "success", "warning", "danger", "muted"];
const sourceName: Record<string, string> = { website: "Website form", project_builder: "Project builder", assistant_brief: "Assistant brief", project_builder_consultation: "Builder consultation", assistant_brief_consultation: "Assistant consultation" };

// The report only lists weeks that had leads; the graph needs the quiet weeks too, or it would hide them.
function everyWeek(r: Report) {
  const counts = new Map(r.weekly.map((w) => [w.week, w.count]));
  const day = new Date(`${r.period.from}T00:00:00Z`);
  day.setUTCDate(day.getUTCDate() - ((day.getUTCDay() + 6) % 7)); // back to Monday
  const out: { label: string; value: number }[] = [];
  for (; day <= new Date(`${r.period.to}T00:00:00Z`); day.setUTCDate(day.getUTCDate() + 7)) {
    const key = day.toISOString().slice(0, 10);
    out.push({ label: key, value: counts.get(key) ?? 0 });
  }
  return out;
}
const accent: Record<string, string> = { new: "bg-signal", contacted: "bg-volt", qualified: "bg-success", proposal: "bg-warn", won: "bg-success", lost: "bg-danger", spam: "bg-edge" };
const panel = "rise rounded-2xl border border-edge bg-navy/40 p-5";
const lift = "transition duration-300 hover:-translate-y-1 hover:border-signal";
const delay = (i: number) => ({ animationDelay: `${i * 70}ms` });

const Figure = ({ label, value, href }: { label: string; value: React.ReactNode; href: string }) => (
  <Link href={href} className="group block">
    <span className="block font-display text-4xl font-semibold tracking-tight">{value}</span>
    <span className="text-sm text-mist/60 group-hover:text-signal">{label}</span>
  </Link>
);

export default async function Dashboard() {
  const r = await adminFetch<Dash>("/dashboard");
  if (r.status !== "ok") return <Unavailable />;
  const d = r.data;
  const by = d.leadsByStatus;
  // The board shows the newest three enquiries at each open stage. A stage that fails to load is shown as such, not as empty.
  const board = by ? await Promise.all(open.map((s) => adminFetch<Lead[]>("/leads", { status: s, pageSize: "3" }))) : [];
  const most = by ? Math.max(1, ...leadStatuses.map((s) => by[s] ?? 0)) : 1;
  const report = by ? await adminFetch<Report>("/reports") : null;
  const rep = report?.status === "ok" ? report.data : null;
  const services = by ? await getServices() : [];
  const serviceName = (slug: string) => services.find((s) => s.slug === slug)?.title ?? humanize(slug);
  const openCount = by ? open.reduce((n, s) => n + (by[s] ?? 0), 0) : 0;
  const overdueShare = openCount > 0 ? Math.min(100, Math.round(((d.overdueFollowUps ?? 0) / openCount) * 100)) : 0;

  return (
    <>
      <h1 className="font-display text-2xl font-semibold">Dashboard</h1>
      <p className="text-sm text-mist/60">{by ? "Where your enquiries stand today." : "What is live on your website."}</p>

      {by && (
        <>
          <div className="mt-6 grid gap-2 lg:grid-cols-3">
            <section aria-label="New enquiries" className={`${panel} ${lift}`}>
              <div className="flex items-start justify-between gap-3">
                <Figure label="New in the last 7 days" value={d.newLast7Days} href="/admin/leads?status=new" />
                <Link href="/admin/leads?status=new&assigned=unassigned" className="rounded-lg border border-edge px-2 py-1 text-xs hover:border-signal">{d.unassignedNew} new and unassigned</Link>
              </div>
              <ul aria-label="Leads at each stage" className="mt-4 flex h-16 items-end gap-2">
                {leadStatuses.map((s, i) => (
                  <li key={s} className="flex h-full flex-1 items-end" title={`${s}: ${by[s] ?? 0}`}>
                    <span className="sr-only">{s}: {by[s] ?? 0}</span>
                    <span aria-hidden="true" className={`grow-up block w-full rounded-t ${accent[s]}`} style={{ height: `${Math.max(4, ((by[s] ?? 0) / most) * 100)}%`, ...delay(i) }} />
                  </li>
                ))}
              </ul>
            </section>

            <section aria-label="Follow-ups" className={`${panel} ${lift}`} style={delay(1)}>
              <Figure label="Overdue follow-ups" value={d.overdueFollowUps} href="/admin/leads?overdue=true" />
              <div aria-hidden="true" className="mt-8 h-3 overflow-hidden rounded-full bg-edge">
                <div className="grow-right h-full rounded-full bg-warn" style={{ width: `${overdueShare}%` }} />
              </div>
              <p className="mt-2 text-xs text-mist/60">{overdueShare}% of {openCount} open leads are waiting on you</p>
            </section>

            <section aria-label="Consultations" className={`${panel} ${lift}`} style={delay(2)}>
              <Figure label="Upcoming consultations" value={d.upcomingConsultations} href="/admin/consultations" />
              <div className="mt-6 border-t border-edge/60 pt-3">
                <p className="font-display text-xl font-semibold">{d.avgFirstResponseHours == null ? "No data" : `${d.avgFirstResponseHours.toFixed(1)} h`}</p>
                <p className="text-xs text-mist/60">Average first response (30 days)</p>
              </div>
            </section>
          </div>

          <div className="mt-4 grid gap-2 lg:grid-cols-[1.7fr_1fr]">
            <section className={panel} style={delay(3)}>
              <h2 className="font-display text-lg font-semibold">New leads over the last 90 days</h2>
              {rep ? <TrendChart points={everyWeek(rep)} /> : <p className="mt-6 text-sm text-mist/60">Could not load this chart.</p>}
            </section>
            <section className={panel} style={delay(4)}>
              <h2 className="font-display text-lg font-semibold">All leads by stage</h2>
              <Donut caption="leads" slices={leadStatuses.map((s) => ({ label: s, value: by[s] ?? 0, colour: stageColour[s] }))} />
            </section>
          </div>
          {rep && (
            <div className="mt-4 grid gap-2 lg:grid-cols-3">
              <section className={panel} style={delay(5)}>
                <h2 className="font-display text-lg font-semibold">Where leads come from</h2>
                <p className="text-xs text-mist/60">Last 90 days</p>
                <Donut caption="leads" slices={rep.sources.map((x, i) => ({ label: sourceName[x.key] ?? x.key.replace(/_/g, " "), value: x.count, colour: sliceColours[i % sliceColours.length] }))} />
              </section>
              <section className={panel} style={delay(6)}>
                <h2 className="font-display text-lg font-semibold">Services in demand</h2>
                <p className="text-xs text-mist/60">Last 90 days</p>
                <BarList colour="volt" rows={rep.serviceDemand.slice(0, 5).map((x) => ({ label: serviceName(x.key), value: x.count }))} />
              </section>
              <section className={panel} style={delay(7)}>
                <h2 className="font-display text-lg font-semibold">How far leads get</h2>
                <p className="text-xs text-mist/60">Leads from the last 90 days that reached each stage</p>
                <BarList rows={rep.funnel.map((f) => ({ label: f.stage, value: f.reached, note: f.fromFirstStage == null ? undefined : `${Math.round(f.fromFirstStage * 100)}%` }))} />
              </section>
            </div>
          )}

          <div className="mt-10 flex flex-wrap items-center justify-between gap-3">
            <h2 className="font-display text-lg font-semibold">Leads pipeline</h2>
            <ul className="flex flex-wrap gap-2">
              {leadStatuses.map((s) => (
                <li key={s}><Link href={`/admin/leads?status=${s}`} className="flex items-center gap-2 rounded-full border border-edge px-3 py-1 text-xs transition hover:border-signal"><Badge value={s} /> {by[s] ?? 0}</Link></li>
              ))}
            </ul>
          </div>
          <div className="mt-4 grid items-start gap-3 sm:grid-cols-2 xl:grid-cols-4">
            {open.map((s, col) => {
              const list = board[col];
              return (
                <section key={s} aria-label={`${s} leads`} className="rise rounded-2xl border border-edge bg-navy/20 p-2" style={delay(col + 3)}>
                  <h3 className="flex items-center gap-2 px-2 py-1 text-sm font-medium capitalize">
                    <span aria-hidden="true" className={`h-2 w-2 rounded-full ${accent[s]}`} />{s}
                    <span className="rounded-md bg-edge px-1.5 text-xs text-mist/70">{by[s] ?? 0}</span>
                  </h3>
                  {list?.status !== "ok" ? <p className="px-2 py-4 text-xs text-mist/60">Could not load these leads.</p>
                    : list.data.length === 0 ? <p className="m-1 rounded-xl border border-dashed border-edge p-4 text-center text-xs text-mist/60">Nothing here yet.</p>
                    : (
                      <ul className="space-y-2">
                        {list.data.map((l) => (
                          <li key={l.id}>
                            <Link href={`/admin/leads/${l.id}`} className={`block rounded-xl border border-edge bg-ink p-3 ${lift}`}>
                              <span className="flex items-center justify-between gap-2 text-xs text-mist/60">
                                <span className="truncate">{l.serviceSlug ? serviceName(l.serviceSlug) : "Service not chosen"}</span>
                                {l.priority && <Badge value={l.priority} />}
                              </span>
                              <span className="mt-2 block truncate font-medium">{l.fullName}</span>
                              <span className="block truncate text-xs text-mist/60">{l.organization || "No organisation given"}</span>
                              <span className="mt-2 flex justify-between gap-2 border-t border-edge/60 pt-2 text-xs text-mist/60">
                                <span>{formatDateTime(l.createdAt)}</span><span className="truncate">{l.assignedName || "Unassigned"}</span>
                              </span>
                            </Link>
                          </li>
                        ))}
                      </ul>
                    )}
                </section>
              );
            })}
          </div>
        </>
      )}

      <div className={`mt-10 grid gap-2 ${d.recentActivity ? "lg:grid-cols-[1fr_1.4fr]" : ""}`}>
        <section className={panel} style={delay(6)}>
          <h2 className="font-display text-lg font-semibold">Published on the website</h2>
          <ul className="mt-4 grid grid-cols-3 gap-3">
            {([["Articles", d.published.articles], ["Projects", d.published.projects], ["Products", d.published.products]] as const).map(([label, n]) => (
              <li key={label} className="rounded-xl border border-edge bg-ink p-3"><span className="block font-display text-2xl font-semibold">{n}</span><span className="text-xs text-mist/60">{label}</span></li>
            ))}
          </ul>
        </section>
        {d.recentActivity && (
          <section className={panel} style={delay(7)}>
            <h2 className="font-display text-lg font-semibold">Recent activity</h2>
            {d.recentActivity.length === 0 ? <p className="mt-3 text-sm text-mist/60">Nothing yet.</p> : (
              <ul className="mt-3 max-h-72 overflow-y-auto text-sm">
                {d.recentActivity.map((a, i) => (
                  <li key={i} className="flex flex-wrap items-center gap-x-3 border-b border-edge/40 py-2 last:border-0">
                    <span aria-hidden="true" className="h-2 w-2 rounded-full bg-signal" />
                    <span>{a.actor} {describeAction(a.action)}</span>
                    {a.entity === "lead" && a.entityId && <Link className="text-signal hover:underline" href={`/admin/leads/${a.entityId}`}>View</Link>}
                    <span className="ml-auto text-xs text-mist/60">{formatDateTime(a.createdAt)}</span>
                  </li>
                ))}
              </ul>
            )}
          </section>
        )}
      </div>
    </>
  );
}
