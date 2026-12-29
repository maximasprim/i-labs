import { ServiceIcon } from "@/components/ServiceIcon";
import { TrackView } from "@/components/analytics/TrackView";
import Link from "next/link";
import { notFound } from "next/navigation";
import type { Metadata } from "next";
import { site } from "@/config/site";
import { processSteps } from "@/data/process";
import { JsonLd } from "@/components/JsonLd";
import { breadcrumb, faqPage } from "@/lib/jsonld";
import { getService, getServices } from "@/lib/siteContent";

export async function generateStaticParams() {
  return (await getServices()).map((s) => ({ slug: s.slug }));
}

export async function generateMetadata(props: { params: Promise<{ slug: string }> }): Promise<Metadata> {
  const params = await props.params;
  const s = await getService(params.slug);
  return s ? { title: s.title, description: s.summary, alternates: { canonical: `/services/${s.slug}` } } : {};
}

export default async function ServicePage(props: { params: Promise<{ slug: string }> }) {
  const params = await props.params;
  const s = await getService(params.slug);
  if (!s) notFound();
  return (
    <article className="mx-auto max-w-3xl px-5 py-16">
      <JsonLd data={breadcrumb(site.url, [{ name: "Home", path: "/" }, { name: "Services", path: "/services" }, { name: s.title, path: `/services/${s.slug}` }])} />
      {s.faqs.length > 0 && <JsonLd data={faqPage(s.faqs)} />}
      <p className="text-sm"><Link className="text-signal underline underline-offset-2 hover:no-underline" href="/services">All services</Link></p>
      <div className="mt-6"><ServiceIcon slug={s.slug} /></div>
      <p className="mt-6 text-sm text-mist/60">{s.category}</p>
      <TrackView event="service_view" slug={s.slug} />
      <h1 className="mt-1 font-display text-4xl font-semibold">{s.title}</h1>
      <p className="mt-4 text-lg text-mist/75">{s.summary}</p>

      {s.problem && (
        <section aria-labelledby="problem">
          <h2 id="problem" className="mt-10 font-display text-xl font-semibold">The problem</h2>
          <p className="mt-2 text-mist/80">{s.problem}</p>
        </section>
      )}
      {s.solution && (
        <section aria-labelledby="solution">
          <h2 id="solution" className="mt-8 font-display text-xl font-semibold">How we help</h2>
          <p className="mt-2 text-mist/80">{s.solution}</p>
        </section>
      )}

      <h2 className="mt-10 font-display text-xl font-semibold">What we deliver</h2>
      <ul className="mt-3 grid gap-2 sm:grid-cols-2">{s.items.map((i) => <li key={i} className="rounded-lg border border-edge px-4 py-2 text-sm">{i}</li>)}</ul>

      <h2 className="mt-10 font-display text-xl font-semibold">How we work together</h2>
      <ol className="mt-3 space-y-2 text-sm">
        {processSteps.map(([title, text], i) => (
          <li key={title} className="flex gap-3"><span aria-hidden className="w-6 shrink-0 text-mist/60">{i + 1}.</span><span><strong className="font-medium text-white">{title}.</strong> <span className="text-mist/75">{text}</span></span></li>
        ))}
      </ol>

      {s.tech.length > 0 && (
        <>
          <h2 className="mt-10 font-display text-xl font-semibold">Relevant technology</h2>
          <p className="mt-2 text-mist/70">{s.tech.join(", ")}</p>
        </>
      )}

      {s.faqs.length > 0 && (
        <section aria-labelledby="faq">
          <h2 id="faq" className="mt-10 font-display text-xl font-semibold">Questions</h2>
          <div className="mt-3 divide-y divide-edge/60 rounded-xl border border-edge">
            {s.faqs.map((f) => (
              <details key={f.question} className="group px-4 py-3">
                <summary className="cursor-pointer list-none font-medium marker:content-none">{f.question}</summary>
                <p className="mt-2 text-sm text-mist/75">{f.answer}</p>
              </details>
            ))}
          </div>
        </section>
      )}

      <div className="mt-12 flex flex-wrap gap-3">
        <Link href={`/start-a-project?service=${s.slug}`} className="inline-block rounded-full bg-signal px-6 py-3 font-medium text-ink hover:bg-white">Start a project</Link>
        <Link href="/book-a-consultation" className="inline-block rounded-full border border-edge px-6 py-3 font-medium hover:border-signal">Book a consultation</Link>
      </div>
    </article>
  );
}
