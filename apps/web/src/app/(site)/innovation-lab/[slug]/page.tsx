import Link from "next/link";
import { notFound } from "next/navigation";
import type { Metadata } from "next";
import { api } from "@/lib/api";
import type { Product } from "@/lib/types";
import { ownershipLabel, stageLabel } from "@/lib/format";
import { breadcrumb } from "@/lib/jsonld";
import { JsonLd } from "@/components/JsonLd";
import { site } from "@/config/site";

export const revalidate = 60;

export async function generateMetadata(props: { params: Promise<{ slug: string }> }): Promise<Metadata> {
  const params = await props.params;
  const r = await api<Product>(`/products/${params.slug}`);
  if (r.status !== "ok") return {};
  return { title: r.data.name, description: r.data.problem.slice(0, 160) || undefined, alternates: { canonical: `/innovation-lab/${r.data.slug}` } };
}

export default async function ProductPage(props: { params: Promise<{ slug: string }> }) {
  const params = await props.params;
  const r = await api<Product>(`/products/${params.slug}`);
  if (r.status === "notfound") notFound();
  // Throwing (instead of rendering a notice) lets Next keep serving the last good page and avoids caching an error state.
  if (r.status === "unavailable") throw new Error("content API unavailable");
  const p = r.data;
  return (
    <article className="mx-auto max-w-3xl px-5 py-16">
      <JsonLd data={breadcrumb(site.url, [{ name: "Home", path: "/" }, { name: "Innovation Lab", path: "/innovation-lab" }, { name: p.name, path: `/innovation-lab/${p.slug}` }])} />
      <p className="text-sm"><Link className="text-signal hover:underline" href="/innovation-lab">All products</Link></p>
      <p className="mt-4 flex flex-wrap gap-2 text-xs">
        <span className="rounded-full border border-signal px-2 py-0.5 text-signal">{stageLabel[p.stage]}</span>
        <span className="rounded-full border border-edge px-2 py-0.5 text-mist/70">{ownershipLabel[p.ownership]}</span>
        <span className="rounded-full border border-edge px-2 py-0.5 text-mist/70">{p.category}</span>
      </p>
      <h1 className="mt-3 font-display text-4xl font-semibold">{p.name}</h1>
      {p.problem && <section className="mt-8"><h2 className="font-display text-xl font-semibold">The problem</h2><p className="mt-2 text-mist/80">{p.problem}</p></section>}
      {p.images.length > 0 && <div className="mt-8 grid gap-4">{p.images.map((i) => <img key={i.url} src={i.url} alt={i.alt} loading="lazy" className="rounded-2xl border border-edge" />)}</div>}
      {p.features.length > 0 && <section className="mt-8"><h2 className="font-display text-xl font-semibold">Key features</h2><ul className="mt-3 grid gap-2 sm:grid-cols-2">{p.features.map((f) => <li key={f} className="rounded-lg border border-edge px-4 py-2 text-sm">{f}</li>)}</ul></section>}
      {p.techStack.length > 0 && <section className="mt-8"><h2 className="font-display text-xl font-semibold">Technology</h2><p className="mt-2 text-mist/70">{p.techStack.join(", ")}</p></section>}
      <p className="mt-8 flex flex-wrap gap-5 text-sm">
        {p.websiteUrl && <a className="text-signal underline" href={p.websiteUrl} target="_blank" rel="noopener noreferrer">Product website</a>}
        {p.demoUrl && <a className="text-signal underline" href={p.demoUrl} target="_blank" rel="noopener noreferrer">Try the demo</a>}
      </p>
      {(p.relatedProjects?.length ?? 0) > 0 && <section className="mt-8"><h2 className="font-display text-xl font-semibold">Related case studies</h2><ul className="mt-2 space-y-1">{p.relatedProjects!.map((l) => <li key={l.slug}><Link className="text-signal hover:underline" href={`/work/${l.slug}`}>{l.title}</Link></li>)}</ul></section>}
      {(p.relatedArticles?.length ?? 0) > 0 && <section className="mt-8"><h2 className="font-display text-xl font-semibold">Related articles</h2><ul className="mt-2 space-y-1">{p.relatedArticles!.map((l) => <li key={l.slug}><Link className="text-signal hover:underline" href={`/insights/${l.slug}`}>{l.title}</Link></li>)}</ul></section>}
      <Link href="/start-a-project" className="mt-10 inline-block rounded-full bg-signal px-6 py-3 font-medium text-ink hover:bg-white">Talk to us about this</Link>
    </article>
  );
}
