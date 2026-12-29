import { ServiceIcon } from "@/components/ServiceIcon";
import Link from "next/link";
import type { Metadata } from "next";
import { getServices, groupByCategory } from "@/lib/siteContent";

export const metadata: Metadata = {
  title: "Services",
  description: "Software development, AI engineering, cybersecurity, cloud, data, design and training from one engineering team, from first idea to maintained product.",
  alternates: { canonical: "/services" },
};

export default async function Services() {
  const groups = groupByCategory(await getServices());
  return (
    <section className="mx-auto max-w-5xl px-5 py-16">
      <h1 className="font-display text-4xl font-semibold">Services</h1>
      <p className="mt-3 max-w-2xl text-mist/75">One team, from first idea to maintained product. Pick one area or combine them: most projects do. Not sure where to start? <Link href="/start-a-project" className="text-signal underline underline-offset-2 hover:no-underline">Tell us about your project</Link> and we will point you to the right mix.</p>
      {groups.map((g) => (
        <section key={g.category} aria-labelledby={`cat-${g.category}`} className="mt-12">
          <h2 id={`cat-${g.category}`} className="font-display text-2xl font-semibold">{g.category}</h2>
          <ul className="mt-4 grid gap-4 sm:grid-cols-2">
            {g.services.map((s) => (
              <li key={s.slug}>
                <Link href={`/services/${s.slug}`} className="block h-full rounded-2xl border border-edge bg-navy/40 p-5 transition hover:border-signal">
                  <ServiceIcon slug={s.slug} />
                  <h3 className="mt-4 font-display font-semibold">{s.title}</h3>
                  <p className="mt-2 text-sm text-mist/70">{s.summary}</p>
                  <p className="mt-3 text-xs text-mist/60">{s.items.slice(0, 3).join(" · ")}</p>
                </Link>
              </li>
            ))}
          </ul>
        </section>
      ))}
    </section>
  );
}
