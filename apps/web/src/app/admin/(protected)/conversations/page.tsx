import Link from "next/link";
import type { Metadata } from "next";
import { adminFetch } from "@/lib/admin/api";
import { Badge, Forbidden, Unavailable, inputCls } from "@/components/admin/ui";
import { Pagination } from "@/components/Pagination";

export const metadata: Metadata = { title: "Assistant conversations" };
export const dynamic = "force-dynamic";

type Row = { id: string; startedAt: string; lastMessageAt: string; expiresAt: string; messageCount: number; escalated: boolean; preview: string };
type Summary = { retentionDays: number; saving: boolean; total: number };

const when = (iso: string) => new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit", hourCycle: "h23", timeZone: "UTC", timeZoneName: "short" }).format(new Date(iso));

export default async function Conversations(
  props: { searchParams: Promise<{ q?: string; escalated?: string; page?: string }> }
) {
  const searchParams = await props.searchParams;
  const escalated = searchParams.escalated === "true" ? "true" : undefined;
  const q = (searchParams.q ?? "").slice(0, 100);
  const [r, sum] = await Promise.all([
    adminFetch<Row[]>("/conversations", { q: q || undefined, escalated, page: searchParams.page }),
    adminFetch<Summary>("/conversations/summary"),
  ]);
  if (r.status === "forbidden" || sum.status === "forbidden") return <Forbidden />;
  if (r.status !== "ok" || sum.status !== "ok") return <Unavailable />;

  return (
    <>
      <h1 className="font-display text-3xl font-semibold">Assistant conversations</h1>
      <p role="note" className="mt-3 text-sm text-mist/80">
        {sum.data.saving
          ? `Conversations are saved for ${sum.data.retentionDays} ${sum.data.retentionDays === 1 ? "day" : "days"} after the last message, then deleted automatically. Emails, links and phone numbers are removed before saving. Opening a conversation is logged.`
          : "Saving is switched off, so new conversations are not kept. Anything saved earlier is still deleted when its time is up. To turn saving on, set ASSISTANT_RETENTION_DAYS."}
      </p>
      <form method="get" role="search" className="mt-6 flex flex-wrap items-end gap-3">
        <div className="text-sm"><label htmlFor="q">Search messages</label><input id="q" name="q" defaultValue={q} maxLength={100} className={inputCls} /></div>
        <div className="text-sm"><label htmlFor="escalated">Show</label><select id="escalated" name="escalated" defaultValue={escalated ?? ""} className={inputCls}><option value="">All conversations</option><option value="true">Needed a human</option></select></div>
        <button className="rounded-full bg-signal px-5 py-2 text-sm font-medium text-ink hover:bg-white">Apply</button>
      </form>
      {r.data.length === 0 ? (
        <p role="status" className="mt-8 rounded-2xl border border-dashed border-edge p-10 text-center text-sm text-mist/70">No saved conversations{q || escalated ? " match this search" : ""}.</p>
      ) : (
        <div className="mt-6 overflow-x-auto">
          <table className="w-full min-w-[640px] text-left text-sm">
            <caption className="sr-only">Saved assistant conversations</caption>
            <thead className="text-xs text-mist/60"><tr><th className="py-2 pr-4">Last message</th><th className="pr-4">Started with</th><th className="pr-4">Messages</th><th>Deleted on</th></tr></thead>
            <tbody>
              {r.data.map((c) => (
                <tr key={c.id} className="border-t border-edge/50 align-top">
                  <td className="py-3 pr-4 whitespace-nowrap">{when(c.lastMessageAt)}{c.escalated && <span className="ml-2"><Badge value="escalated" /></span>}</td>
                  <td className="pr-4"><Link href={`/admin/conversations/${c.id}`} className="block max-w-md truncate text-signal hover:underline">{c.preview || "(no text)"}</Link></td>
                  <td className="pr-4">{c.messageCount}</td>
                  <td className="whitespace-nowrap text-xs text-mist/60">{when(c.expiresAt)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {r.meta && <Pagination meta={r.meta} basePath="/admin/conversations" params={{ q: q || undefined, escalated, page: searchParams.page }} />}
    </>
  );
}
