import Link from "next/link";
import { notFound } from "next/navigation";
import type { Metadata } from "next";
import { getIndustries, getIndustry, getServices } from "@/lib/siteContent";

export async function generateStaticParams() {
  return (await getIndustries()).map((i) => ({ slug: i.slug }));
}

export async function generateMetadata(props: { params: Promise<{ slug: string }> }): Promise<Metadata> {
  const params = await props.params;
  const i = await getIndustry(params.slug);
  return i ? { title: `${i.name} technology`, description: i.note, alternates: { canonical: `/industries/${i.slug}` } } : {};
}

export default async function IndustryPage(props: { params: Promise<{ slug: string }> }) {
  const params = await props.params;
  const [i, services] = await Promise.all([getIndustry(params.slug), getServices()]);
  if (!i) notFound();
  const related = i.services.map((s) => services.find((x) => x.slug === s)).filter((s): s is NonNullable<typeof s> => !!s);
  return (
    <article className="mx-auto max-w-3xl px-5 py-16">
      <p className="text-sm"><Link className="text-signal hover:underline" href="/industries">All industries</Link></p>
      <h1 className="mt-3 font-display text-4xl font-semibold">{i.name}</h1>
      <p className="mt-4 text-lg text-mist/75">{i.note}</p>
      <h2 className="mt-10 font-display text-xl font-semibold">Where technology can help</h2>
      <ul className="mt-3 space-y-2">{i.needs.map((n) => <li key={n} className="rounded-lg border border-edge px-4 py-2 text-sm">{n}</li>)}</ul>
      <h2 className="mt-10 font-display text-xl font-semibold">Services that usually apply</h2>
      <ul className="mt-3 space-y-3">
        {related.map((s) => (
          <li key={s.slug}><Link href={`/services/${s.slug}`} className="font-medium text-signal hover:underline">{s.title}</Link><p className="text-sm text-mist/70">{s.summary}</p></li>
        ))}
      </ul>
      <Link href={`/start-a-project?service=${related[0]?.slug ?? ""}`} className="mt-10 inline-block rounded-full bg-signal px-6 py-3 font-medium text-ink hover:bg-white">Discuss your project</Link>
    </article>
  );
}
