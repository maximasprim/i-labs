"use client";
import Link from "next/link";
import { useState } from "react";
import { challenges } from "@/data/solutions";
import { services as defaultServices, type Service } from "@/data/services";

export function SolutionsExplorer({ services = defaultServices }: { services?: Service[] }) {
  const [id, setId] = useState<string>(challenges[0].id);
  const current = challenges.find((c) => c.id === id)!;
  const matched = current.services.map((s) => services.find((x) => x.slug === s)!).filter(Boolean);

  return (
    <div className="grid gap-8 md:grid-cols-[minmax(0,2fr)_minmax(0,3fr)]">
      <div role="radiogroup" aria-label="Your challenge" className="space-y-2">
        {challenges.map((c) => (
          <button key={c.id} role="radio" aria-checked={id === c.id} onClick={() => setId(c.id)}
            className={`w-full rounded-xl border px-4 py-3 text-left text-sm transition ${id === c.id ? "border-signal bg-navy text-white" : "border-edge text-mist/80 hover:border-volt"}`}>
            {c.label}
          </button>
        ))}
      </div>
      <div aria-live="polite" className="rounded-2xl border border-edge bg-navy/60 p-6">
        <h3 className="font-display text-lg font-semibold">Where we would start</h3>
        {matched.length > 0 ? (
          <ul className="mt-4 space-y-4">
            {matched.map((s) => (
              <li key={s.slug}>
                <Link href={`/services/${s.slug}`} className="font-medium text-signal hover:underline">{s.title}</Link>
                <p className="text-sm text-mist/70">{s.summary}</p>
              </li>
            ))}
          </ul>
        ) : (
          // Staff can archive or rename services, so none of the usual suggestions may exist right now.
          <p className="mt-4 text-sm text-mist/70">Tell us about your project and we will suggest where to start, or <Link href="/services" className="text-signal underline underline-offset-2 hover:no-underline">browse all services</Link>.</p>
        )}
        <Link href={matched[0] ? `/start-a-project?service=${matched[0].slug}` : "/start-a-project"} className="mt-6 inline-block rounded-full bg-signal px-5 py-2.5 text-sm font-medium text-ink hover:bg-white">{current.cta}</Link>
        <p className="mt-3 text-xs text-mist/60">Suggestions are a starting point. Scope and timelines are confirmed by our team.</p>
      </div>
    </div>
  );
}
