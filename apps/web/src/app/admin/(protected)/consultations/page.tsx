import Link from "next/link";
import type { Metadata } from "next";
import { adminFetch } from "@/lib/admin/api";
import { api } from "@/lib/api";
import { Badge, Forbidden, Unavailable, inputCls } from "@/components/admin/ui";
import { ConsultationActions } from "@/components/admin/ConsultationActions";
import { Pagination } from "@/components/Pagination";

export const metadata: Metadata = { title: "Consultations" };
export const dynamic = "force-dynamic";

type Row = { id: string; reference: string; fullName: string; email: string; visitorTimezone: string; startsAt: string; durationMinutes: number; topic: string; status: string; meetingUrl: string; inquiryId: string | null };
const views = [["upcoming", "Upcoming"], ["requested", "Waiting for confirmation"], ["confirmed", "Confirmed"], ["completed", "Completed"], ["cancelled", "Cancelled"], ["all", "All"]];

const when = (iso: string, tz: string) => new Intl.DateTimeFormat("en-GB", { timeZone: tz, weekday: "short", day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit", hourCycle: "h23", timeZoneName: "short" }).format(new Date(iso));
const safeZone = (tz: string) => { try { new Intl.DateTimeFormat("en", { timeZone: tz }); return tz; } catch { return "UTC"; } };

export default async function Consultations(props: { searchParams: Promise<{ view?: string; page?: string }> }) {
  const searchParams = await props.searchParams;
  const view = views.some(([v]) => v === searchParams.view) ? searchParams.view! : "upcoming";
  const params = view === "upcoming" ? { upcoming: "true" } : view === "all" ? {} : { status: view };
  const [r, cfg] = await Promise.all([adminFetch<Row[]>("/consultations", { ...params, page: searchParams.page }), api<{ enabled: boolean; businessTimezone?: string }>("/consultations/config")]);
  if (r.status === "forbidden") return <Forbidden />;
  if (r.status !== "ok") return <Unavailable />;
  const biz = safeZone(cfg.status === "ok" && cfg.data.businessTimezone ? cfg.data.businessTimezone : "UTC");

  return (
    <>
      <div className="flex flex-wrap items-end justify-between gap-3">
        <h1 className="font-display text-3xl font-semibold">Consultations</h1>
        {cfg.status === "ok" && !cfg.data.enabled && <p role="note" className="text-sm text-warn">Booking is switched off. <Link href="/admin/availability" className="underline">Open availability</Link></p>}
      </div>
      <form method="get" role="search" className="mt-6 flex flex-wrap items-end gap-3">
        <div className="text-sm"><label htmlFor="view">Show</label><select id="view" name="view" defaultValue={view} className={inputCls}>{views.map(([v, l]) => <option key={v} value={v}>{l}</option>)}</select></div>
        <button className="rounded-full bg-signal px-5 py-2 text-sm font-medium text-ink hover:bg-white">Apply</button>
      </form>
      <p className="mt-3 text-xs text-mist/60">Times are shown in {biz}, with the visitor&apos;s own time below.</p>
      {r.data.length === 0 ? (
        <p role="status" className="mt-8 rounded-2xl border border-dashed border-edge p-10 text-center text-sm text-mist/70">No consultations here.</p>
      ) : (
        <div className="mt-6 overflow-x-auto">
          <table className="w-full min-w-[760px] text-left text-sm">
            <caption className="sr-only">Consultations</caption>
            <thead className="text-xs text-mist/60"><tr><th className="py-2 pr-4">When</th><th className="pr-4">Visitor</th><th className="pr-4">Status</th><th>Actions</th></tr></thead>
            <tbody>
              {r.data.map((c) => (
                <tr key={c.id} className="border-t border-edge/50 align-top">
                  <td className="py-3 pr-4"><strong>{when(c.startsAt, biz)}</strong><br /><span className="text-xs text-mist/60">{c.durationMinutes} min · visitor: {when(c.startsAt, safeZone(c.visitorTimezone))}</span><br /><span className="text-xs text-mist/60">{c.reference}</span></td>
                  <td className="pr-4">{c.fullName}<br /><span className="text-xs text-mist/60">{c.email}</span>{c.topic && <span className="mt-1 block whitespace-pre-wrap break-words text-xs text-mist/70">{c.topic}</span>}{c.inquiryId && <Link href={`/admin/leads/${c.inquiryId}`} className="mt-1 block text-xs text-signal hover:underline">View lead</Link>}</td>
                  <td className="pr-4"><Badge value={c.status} />{c.meetingUrl && <span className="mt-1 block max-w-[14rem] truncate text-xs text-mist/60" title={c.meetingUrl}>{c.meetingUrl}</span>}</td>
                  <td><ConsultationActions id={c.id} status={c.status} /></td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {r.meta && <Pagination meta={r.meta} basePath="/admin/consultations" params={{ view, page: searchParams.page }} />}
    </>
  );
}
