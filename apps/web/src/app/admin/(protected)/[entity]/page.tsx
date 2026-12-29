import Link from "next/link";
import { notFound } from "next/navigation";
import { adminFetch } from "@/lib/admin/api";
import { entities, type EntityKey } from "@/lib/admin/entities";
import { formatDateTime } from "@/lib/admin/format";
import { Badge, Forbidden, Unavailable, inputCls } from "@/components/admin/ui";
import { Pagination } from "@/components/Pagination";

export const dynamic = "force-dynamic";
type Row = { id: string; slug: string; title: string; status: string; extra: string; publishAt: string | null; updatedAt: string };

export async function generateMetadata(props: { params: Promise<{ entity: string }> }) {
  const params = await props.params;
  return { title: entities[params.entity as EntityKey]?.plural ?? "Content" };
}

export default async function ContentList(
  props: { params: Promise<{ entity: string }>; searchParams: Promise<{ q?: string; status?: string; page?: string }> }
) {
  const searchParams = await props.searchParams;
  const params = await props.params;
  const entity = entities[params.entity as EntityKey];
  if (!entity) notFound();
  const q = { q: searchParams.q?.slice(0, 100), status: searchParams.status, page: searchParams.page };
  const r = await adminFetch<Row[]>(`/${entity.key}`, q);
  if (r.status === "forbidden") return <Forbidden />;
  if (r.status === "invalid") return <p role="alert" className="text-danger">{r.message}</p>;
  if (r.status !== "ok") return <Unavailable />;
  const active = !!(q.q || q.status);

  return (
    <>
      <div className="flex flex-wrap items-end justify-between gap-3">
        <h1 className="font-display text-3xl font-semibold">{entity.plural}</h1>
        <Link href={`/admin/${entity.key}/new`} className="rounded-full bg-signal px-5 py-2 text-sm font-medium text-ink hover:bg-white">New {entity.singular}</Link>
      </div>
      <form method="get" role="search" className="mt-6 flex flex-wrap items-end gap-3">
        <div className="text-sm"><label htmlFor="q">Search</label><input id="q" name="q" defaultValue={q.q} maxLength={100} className={inputCls} /></div>
        <div className="text-sm"><label htmlFor="status">Status</label><select id="status" name="status" defaultValue={q.status ?? ""} className={inputCls}><option value="">All</option>{["draft", "scheduled", "published", "archived"].map((s) => <option key={s}>{s}</option>)}</select></div>
        <button className="rounded-full bg-signal px-5 py-2 text-sm font-medium text-ink hover:bg-white">Apply</button>
        {active && <Link href={`/admin/${entity.key}`} className="pb-2 text-sm text-mist/70 hover:text-white">Clear</Link>}
      </form>
      {r.data.length === 0 ? (
        <p role="status" className="mt-8 rounded-2xl border border-dashed border-edge p-10 text-center text-sm text-mist/70">{active ? `No ${entity.key} match those filters.` : `No ${entity.key} yet. Create the first one to see it here.`}</p>
      ) : (
        <div className="mt-6 overflow-x-auto">
          <table className="w-full min-w-[560px] text-left text-sm">
            <caption className="sr-only">{entity.plural}</caption>
            <thead className="text-xs text-mist/60"><tr><th className="py-2 pr-4">Title</th><th className="pr-4">Status</th><th className="pr-4">Detail</th><th>Updated</th></tr></thead>
            <tbody>
              {r.data.map((x) => (
                <tr key={x.id} className="border-t border-edge/50">
                  <td className="py-3 pr-4"><Link href={`/admin/${entity.key}/${x.id}`} className="font-medium text-signal hover:underline">{x.title}</Link><br /><span className="text-xs text-mist/60">{entity.publicPath ? entity.publicPath(x.slug) : x.slug}</span></td>
                  <td className="pr-4"><Badge value={x.status} />{x.status === "scheduled" && x.publishAt && <span className="mt-1 block text-xs text-mist/60">{formatDateTime(x.publishAt)}</span>}</td>
                  <td className="pr-4 text-mist/70">{x.extra.replace(/_/g, " ")}</td>
                  <td className="text-mist/70">{formatDateTime(x.updatedAt)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {r.meta && <Pagination meta={r.meta} basePath={`/admin/${entity.key}`} params={q} />}
    </>
  );
}
