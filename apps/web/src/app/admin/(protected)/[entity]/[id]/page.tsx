import Link from "next/link";
import { notFound } from "next/navigation";
import { adminFetch } from "@/lib/admin/api";
import { entities, fromRecord, type EntityKey } from "@/lib/admin/entities";
import { Forbidden, Unavailable } from "@/components/admin/ui";
import { EntityForm } from "@/components/admin/EntityForm";

export const dynamic = "force-dynamic";
export async function generateMetadata(props: { params: Promise<{ entity: string }> }) {
  const params = await props.params;
  return { title: `Edit ${entities[params.entity as EntityKey]?.singular ?? "item"}` };
}

export default async function EditContent(
  props: { params: Promise<{ entity: string; id: string }>; searchParams: Promise<{ saved?: string }> }
) {
  const searchParams = await props.searchParams;
  const params = await props.params;
  const entity = entities[params.entity as EntityKey];
  if (!entity) notFound();
  const r = await adminFetch<Record<string, unknown>>(`/${entity.key}/${params.id}`);
  if (r.status === "notfound") notFound();
  if (r.status === "forbidden") return <Forbidden />;
  if (r.status !== "ok") return <Unavailable />;
  const rec = r.data;
  const live = rec.status === "published" || rec.status === "scheduled";
  return (
    <div className="max-w-3xl">
      <p className="text-sm"><Link href={`/admin/${entity.key}`} className="text-signal hover:underline">All {entity.key}</Link></p>
      <h1 className="mt-3 font-display text-3xl font-semibold">Edit {entity.singular}</h1>
      {searchParams.saved && <p role="status" className="mt-3 text-sm text-success">Created.</p>}
      {live && entity.publicPath && <p className="mt-2 text-sm text-mist/70">Public page: <Link className="text-signal hover:underline" href={entity.publicPath(String(rec.slug))} target="_blank">{entity.publicPath(String(rec.slug))}</Link></p>}
      {entity.key === "articles" && typeof rec.authorName === "string" && rec.authorName && <p className="mt-1 text-xs text-mist/60">Author: {rec.authorName}</p>}
      <div className="mt-8"><EntityForm entityKey={entity.key} id={params.id} initial={fromRecord(entity, rec)} /></div>
    </div>
  );
}
