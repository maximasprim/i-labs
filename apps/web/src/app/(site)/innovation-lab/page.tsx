import Link from "next/link";
import type { Metadata } from "next";
import { api } from "@/lib/api";
import type { Product } from "@/lib/types";
import { ownershipLabel, stageLabel } from "@/lib/format";
import { FilterForm } from "@/components/FilterForm";
import { Pagination } from "@/components/Pagination";
import { EmptyState, Unavailable } from "@/components/Notice";

export const metadata: Metadata = {
  title: "Innovation Lab",
  description: "Software products, SaaS platforms and AI tools from PriMus Solutions, with clear status and ownership.",
  alternates: { canonical: "/innovation-lab" },
};

type Facets = { categories: string[]; stages: string[]; ownerships: string[] };

export default async function Lab(
  props: { searchParams: Promise<{ category?: string; stage?: string; ownership?: string; page?: string }> }
) {
  const searchParams = await props.searchParams;
  const params = { category: searchParams.category, stage: searchParams.stage, ownership: searchParams.ownership, page: searchParams.page };
  const [list, facets] = await Promise.all([api<Product[]>("/products", params), api<Facets>("/products/facets")]);
  const filtered = !!(params.category || params.stage || params.ownership);

  return (
    <section className="mx-auto max-w-7xl px-5 py-16">
      <h1 className="font-display text-4xl font-semibold">Innovation Lab</h1>
      <p className="mt-3 max-w-2xl text-mist/75">Products and prototypes in development. Every entry shows its stage and whether it is a PriMus product, a client solution, an experiment or a third-party integration.</p>
      <div className="mt-8">
        {list.status === "unavailable" && <Unavailable />}
        {list.status === "ok" && (
          <>
            {facets.status === "ok" && facets.data.categories.length > 0 && (
              <FilterForm action="/innovation-lab" fields={[
                { name: "category", label: "Category", value: params.category, options: facets.data.categories.map((c) => ({ value: c, label: c })) },
                { name: "stage", label: "Stage", value: params.stage, options: facets.data.stages.map((s) => ({ value: s, label: stageLabel[s] ?? s })) },
                { name: "ownership", label: "Ownership", value: params.ownership, options: facets.data.ownerships.map((o) => ({ value: o, label: ownershipLabel[o] ?? o })) },
              ]} />
            )}
            {list.data.length === 0 ? (
              <EmptyState title="No products published yet" text="Our product work will appear here as it reaches a stage we are ready to share." filtered={filtered} clearHref="/innovation-lab" />
            ) : (
              <ul className="grid gap-5 md:grid-cols-2 lg:grid-cols-3">
                {list.data.map((p) => (
                  <li key={p.slug}>
                    <Link href={`/innovation-lab/${p.slug}`} className="block h-full rounded-2xl border border-edge bg-navy/40 p-6 transition hover:border-signal">
                      <p className="flex flex-wrap gap-2 text-xs">
                        <span className="rounded-full border border-signal px-2 py-0.5 text-signal">{stageLabel[p.stage]}</span>
                        <span className="rounded-full border border-edge px-2 py-0.5 text-mist/70">{ownershipLabel[p.ownership]}</span>
                      </p>
                      <h2 className="mt-3 font-display text-xl font-semibold">{p.name}</h2>
                      <p className="text-xs text-mist/60">{p.category}</p>
                      {p.problem && <p className="mt-2 line-clamp-3 text-sm text-mist/70">{p.problem}</p>}
                    </Link>
                  </li>
                ))}
              </ul>
            )}
            {list.meta && <Pagination meta={list.meta} basePath="/innovation-lab" params={params} />}
          </>
        )}
      </div>
    </section>
  );
}
