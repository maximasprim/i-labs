import Link from "next/link";
import type { Metadata } from "next";
import { api } from "@/lib/api";
import type { Article, Facet } from "@/lib/types";
import { formatDate } from "@/lib/format";
import { FilterForm } from "@/components/FilterForm";
import { Pagination } from "@/components/Pagination";
import { EmptyState, Unavailable } from "@/components/Notice";

export const metadata: Metadata = {
  title: "Insights",
  description: "Software engineering, AI implementation, cybersecurity and digital transformation articles from PriMus Solutions.",
  alternates: { canonical: "/insights" },
};

type Facets = { categories: Facet[]; tags: Facet[] };

export default async function Insights(
  props: { searchParams: Promise<{ q?: string; category?: string; tag?: string; page?: string }> }
) {
  const searchParams = await props.searchParams;
  const params = { q: searchParams.q?.slice(0, 100), category: searchParams.category, tag: searchParams.tag, page: searchParams.page };
  const [list, facets] = await Promise.all([api<Article[]>("/articles", { ...params, pageSize: "9" }), api<Facets>("/articles/facets")]);
  const filtered = !!(params.q || params.category || params.tag);

  return (
    <section className="mx-auto max-w-5xl px-5 py-16">
      <h1 className="font-display text-4xl font-semibold">Insights</h1>
      <p className="mt-3 max-w-2xl text-mist/75">Practical writing on building, securing and running software.</p>
      <div className="mt-8">
        {list.status === "unavailable" && <Unavailable />}
        {list.status === "ok" && (
          <>
            <FilterForm action="/insights" fields={[
              { name: "q", label: "Search", value: params.q, search: true },
              { name: "category", label: "Category", value: params.category, options: facets.status === "ok" ? facets.data.categories.map((c) => ({ value: c.slug, label: c.name })) : [] },
              { name: "tag", label: "Tag", value: params.tag, options: facets.status === "ok" ? facets.data.tags.map((t) => ({ value: t.slug, label: t.name })) : [] },
            ]} />
            {list.data.length === 0 ? (
              <EmptyState title="No articles published yet" text="We are preparing our first articles. Check back soon." filtered={filtered} clearHref="/insights" />
            ) : (
              <ul className="space-y-5">
                {list.data.map((a) => (
                  <li key={a.slug}>
                    <article className="rounded-2xl border border-edge bg-navy/40 p-6 transition hover:border-signal">
                      <p className="text-xs text-mist/60">{a.categoryName && <>{a.categoryName} · </>}{formatDate(a.publishedAt)} · {a.readingMinutes} min read</p>
                      <h2 className="mt-2 font-display text-xl font-semibold"><Link href={`/insights/${a.slug}`} className="hover:text-signal">{a.title}</Link></h2>
                      {a.excerpt && <p className="mt-2 text-sm text-mist/70">{a.excerpt}</p>}
                    </article>
                  </li>
                ))}
              </ul>
            )}
            {list.meta && <Pagination meta={list.meta} basePath="/insights" params={params} />}
          </>
        )}
      </div>
    </section>
  );
}
