import Link from "next/link";
import { notFound } from "next/navigation";
import type { Metadata } from "next";
import { api } from "@/lib/api";
import type { Project } from "@/lib/types";
import { getIndustries } from "@/lib/siteContent";
import { designationLabel, humanize } from "@/lib/format";
import { breadcrumb } from "@/lib/jsonld";
import { JsonLd } from "@/components/JsonLd";
import { site } from "@/config/site";

export const revalidate = 60;

export async function generateMetadata(props: { params: Promise<{ slug: string }> }): Promise<Metadata> {
  const params = await props.params;
  const r = await api<Project>(`/projects/${params.slug}`);
  if (r.status !== "ok") return {};
  return { title: r.data.name, description: r.data.challenge.slice(0, 160) || undefined, alternates: { canonical: `/work/${r.data.slug}` } };
}

export default async function ProjectPage(props: { params: Promise<{ slug: string }> }) {
  const params = await props.params;
  const r = await api<Project>(`/projects/${params.slug}`);
  if (r.status === "notfound") notFound();
  // Throwing (instead of rendering a notice) lets Next keep serving the last good page and avoids caching an error state.
  if (r.status === "unavailable") throw new Error("content API unavailable");
  const p = r.data;
  const industry = (await getIndustries()).find((i) => i.slug === p.industrySlug)?.name;
  return (
    <article className="mx-auto max-w-3xl px-5 py-16">
      <JsonLd data={breadcrumb(site.url, [{ name: "Home", path: "/" }, { name: "Our work", path: "/work" }, { name: p.name, path: `/work/${p.slug}` }])} />
      <p className="text-sm"><Link className="text-signal hover:underline" href="/work">All work</Link></p>
      <p className="mt-4 text-xs text-signal">{designationLabel[p.designation]}{industry && ` · ${industry}`}{p.solutionType && ` · ${humanize(p.solutionType)}`}</p>
      <h1 className="mt-2 font-display text-4xl font-semibold">{p.name}</h1>
      {p.images.length > 0 && (
        <div className="mt-8 grid gap-4">{p.images.map((i) => <img key={i.url} src={i.url} alt={i.alt} loading="lazy" className="rounded-2xl border border-edge" />)}</div>
      )}
      {([["Challenge", p.challenge], ["Solution", p.solution], ["Results", p.results]] as const).filter(([, t]) => t).map(([h, t]) => (
        <section key={h} className="mt-8"><h2 className="font-display text-xl font-semibold">{h}</h2><p className="mt-2 whitespace-pre-line text-mist/80">{t}</p></section>
      ))}
      {p.technologies.length > 0 && <section className="mt-8"><h2 className="font-display text-xl font-semibold">Technologies</h2><p className="mt-2 text-mist/70">{p.technologies.join(", ")}</p></section>}
      {p.externalUrl && <p className="mt-8"><a className="text-signal underline" href={p.externalUrl} target="_blank" rel="noopener noreferrer">Visit the project</a></p>}
      <Link href="/start-a-project" className="mt-10 inline-block rounded-full bg-signal px-6 py-3 font-medium text-ink hover:bg-white">Start a similar project</Link>
    </article>
  );
}
