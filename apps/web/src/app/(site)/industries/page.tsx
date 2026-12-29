import Link from "next/link";
import type { Metadata } from "next";
import { getIndustries } from "@/lib/siteContent";

export const metadata: Metadata = {
  title: "Industries",
  description: "How software, AI and secure infrastructure can address the needs of different sectors.",
  alternates: { canonical: "/industries" },
};

export default async function Industries() {
  const industries = await getIndustries();
  return (
    <section className="mx-auto max-w-4xl px-5 py-16">
      <h1 className="font-display text-4xl font-semibold">Industries</h1>
      <p className="mt-3 max-w-2xl text-mist/75">Each sector has its own constraints. These pages describe where technology tends to help, as a starting point for a conversation. They are not claims of past client work.</p>
      <ul className="mt-10 grid gap-4 sm:grid-cols-2">
        {industries.map((i) => (
          <li key={i.slug}>
            <Link href={`/industries/${i.slug}`} className="block h-full rounded-2xl border border-edge bg-navy/40 p-5 transition hover:border-signal">
              <h2 className="font-display font-semibold">{i.name}</h2>
              <p className="mt-2 text-sm text-mist/70">{i.note}</p>
            </Link>
          </li>
        ))}
      </ul>
    </section>
  );
}
