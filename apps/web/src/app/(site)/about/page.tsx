import Link from "next/link";
import type { Metadata } from "next";
import { site } from "@/config/site";

export const metadata: Metadata = {
  title: "About",
  description: "How PriMus Solutions approaches software, AI and secure digital systems.",
  alternates: { canonical: "/about" },
};

const principles = [
  ["Idea to operation", "We cover discovery, design, build, deployment and ongoing support, so you do not have to coordinate several vendors."],
  ["Secure by default", "Validation, access control and data protection are part of the first design, not a final checklist."],
  ["Practical AI", "We use AI where it measurably helps, label what it produces, and keep people in charge of decisions."],
  ["Honest scope", "Estimates are labelled as estimates. We confirm scope, timelines and cost with you before work begins."],
  ["Maintainable systems", "We favour simple, documented architecture that your team can run and extend."],
];

export default function About() {
  return (
    <article className="mx-auto max-w-3xl px-5 py-16">
      <h1 className="font-display text-4xl font-semibold">About {site.name}</h1>
      <p className="mt-5 text-lg text-mist/75">{site.name} is a software engineering, AI and digital transformation company. We help startups, SMEs, institutions and NGOs take an idea to a deployed, secured and maintained digital solution.</p>
      <h2 className="mt-12 font-display text-2xl font-semibold">How we work</h2>
      <dl className="mt-5 space-y-5">
        {principles.map(([t, d]) => (
          <div key={t} className="border-l-2 border-signal pl-4"><dt className="font-medium">{t}</dt><dd className="text-mist/70">{d}</dd></div>
        ))}
      </dl>
      {site.trustElements.length > 0 && (
        <>
          <h2 className="mt-12 font-display text-2xl font-semibold">Credentials</h2>
          <ul className="mt-4 space-y-2">{site.trustElements.map((t) => <li key={t.label}><strong>{t.label}</strong>: {t.detail}</li>)}</ul>
        </>
      )}
      <div className="mt-12 flex flex-wrap gap-3">
        <Link href="/start-a-project" className="rounded-full bg-signal px-6 py-3 font-medium text-ink hover:bg-white">Start a project</Link>
        <Link href="/#services" className="rounded-full border border-edge px-6 py-3 hover:border-signal">See our services</Link>
      </div>
    </article>
  );
}
