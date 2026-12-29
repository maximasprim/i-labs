import Link from "next/link";
import { notFound } from "next/navigation";
import { entities, type EntityKey } from "@/lib/admin/entities";
import { EntityForm } from "@/components/admin/EntityForm";

export async function generateMetadata(props: { params: Promise<{ entity: string }> }) {
  const params = await props.params;
  return { title: `New ${entities[params.entity as EntityKey]?.singular ?? "item"}` };
}

export default async function NewContent(props: { params: Promise<{ entity: string }> }) {
  const params = await props.params;
  const entity = entities[params.entity as EntityKey];
  if (!entity) notFound();
  return (
    <div className="max-w-3xl">
      <p className="text-sm"><Link href={`/admin/${entity.key}`} className="text-signal hover:underline">All {entity.key}</Link></p>
      <h1 className="mb-8 mt-3 font-display text-3xl font-semibold">New {entity.singular}</h1>
      <EntityForm entityKey={entity.key} initial={entity.defaults} />
    </div>
  );
}
