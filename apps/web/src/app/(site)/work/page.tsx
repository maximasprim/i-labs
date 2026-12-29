import Link from "next/link";
import type { Metadata } from "next";
import { api } from "@/lib/api";
import type { Project } from "@/lib/types";
import { getIndustries } from "@/lib/siteContent";
import { designationLabel, humanize } from "@/lib/format";
import { FilterForm } from "@/components/FilterForm";
import { Pagination } from "@/components/Pagination";
import { EmptyState, Unavailable } from "@/components/Notice";

export const metadata: Metadata = {
  title: "Our work",
  description: "Selected projects, solutions and technical demonstrations from PriMus Solutions.",
  alternates: { canonical: "/work" },
};

type Facets = { industries: string[]; types: string[]; technologies: { slug: string; name: string }[] };

export default async function Work(
  props: { searchParams: Promise<{ industry?: string; type?: string; tech?: string; page?: string }> }
) {
  const searchParams = await props.searchParams;
  const params = { industry: searchParams.industry, type: searchParams.type, tech: searchParams.tech, page: searchParams.page };
  const [list, facets, industries] = await Promise.all([api<Project[]>("/projects", params), api<Facets>("/projects/facets"), getIndustries()]);
  const industryName = (slug: string) => industries.find((i) => i.slug === slug)?.name ?? humanize(slug);
  const filtered = !!(params.industry || params.type || params.tech);

  return (
    <section className="mx-auto max-w-6xl px-5 py-16">
      <h1 className="font-display text-4xl font-semibold">Our work</h1>
      <p className="mt-3 max-w-2xl text-mist/75">Each entry is labelled as a client project, an internal product or a demonstration, so you can see exactly what you are looking at.</p>
      <p className="mt-2 text-sm"><Link className="text-signal hover:underline" href="/innovation-lab">Explore the Innovation Lab</Link></p>

      <div className="mt-8">
        {list.status === "unavailable" && <Unavailable />}
        {list.status === "ok" && (
          <>
            {facets.status === "ok" && (facets.data.industries.length + facets.data.types.length + facets.data.technologies.length > 0) && (
              <FilterForm action="/work" fields={[
                { name: "industry", label: "Industry", value: params.industry, options: facets.data.industries.map((s) => ({ value: s, label: industryName(s) })) },
                { name: "type", label: "Solution type", value: params.type, options: facets.data.types.map((s) => ({ value: s, label: humanize(s) })) },
                { name: "tech", label: "Technology", value: params.tech, options: facets.data.technologies.map((t) => ({ value: t.slug, label: t.name })) },
              ]} />
            )}
            {list.data.length === 0 ? (
              <EmptyState title="Case studies are on the way" text="We are preparing verified project write-ups. Until then, tell us what you need and we will explain how we would approach it." filtered={filtered} clearHref="/work" />
            ) : (
              <ul className="grid gap-5 md:grid-cols-2">
                {list.data.map((p) => (
                  <li key={p.slug}>
                    <Link href={`/work/${p.slug}`} className="block h-full rounded-2xl border border-edge bg-navy/40 p-6 transition hover:border-signal">
                      <p className="text-xs text-signal">{designationLabel[p.designation]}{p.industrySlug && ` · ${industryName(p.industrySlug)}`}</p>
                      <h2 className="mt-2 font-display text-xl font-semibold">{p.name}</h2>
                      {p.challenge && <p className="mt-2 line-clamp-3 text-sm text-mist/70">{p.challenge}</p>}
                      {p.technologies.length > 0 && <p className="mt-3 text-xs text-mist/60">{p.technologies.join(", ")}</p>}
                    </Link>
                  </li>
                ))}
              </ul>
            )}
            {list.meta && <Pagination meta={list.meta} basePath="/work" params={params} />}
          </>
        )}
      </div>
    </section>
  );
}
