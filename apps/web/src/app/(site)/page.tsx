import Link from "next/link";
import { HeroVideo } from "@/components/HeroVideo";
import { HeroNetwork } from "@/components/HeroNetwork";
import { SolutionsExplorer } from "@/components/SolutionsExplorer";
import { processSteps } from "@/data/process";
import { getServices, getTechnologyGroups } from "@/lib/siteContent";
import { industries } from "@/data/industries";
import { site } from "@/config/site";
import { api } from "@/lib/api";
import type { Article, Project } from "@/lib/types";
import { designationLabel, formatDate, humanize } from "@/lib/format";
import { CapabilitiesStrip } from "@/components/CapabilitiesStrip";
import { homeCopy } from "@/lib/homeSettings";
import { ServiceIcon } from "@/components/ServiceIcon";
import { ConsultLink } from "@/components/ConsultLink";
import type { Metadata } from "next";

export const metadata: Metadata = { alternates: { canonical: "/" } };

const heroCards = [
  { title: "AI and automation", text: "Assistants, document intelligence and workflows that take routine work off your team.", href: "/services", tall: false },
  { title: "From idea to launch", text: "Discovery, design, build, deployment and support with one team.", href: "/#process", tall: true },
  { title: "Secure by design", text: "Defensive security built into how systems are planned and run.", href: "/services", tall: false },
];

export default async function Home() {
  const [services, techGroups, projectsRes, articlesRes] = await Promise.all([
    getServices(), getTechnologyGroups(), api<Project[]>("/projects", { pageSize: "3" }), api<Article[]>("/articles", { pageSize: "3" }),
  ]);
  // Real published content only. If there is none yet, or the API is unreachable, the section is left out rather than shown empty or invented.
  const copy = await homeCopy();
  const show = (id: string) => !copy.hidden.includes(id);
  const projects = projectsRes.status === "ok" ? projectsRes.data.slice(0, 3) : [];
  const articles = articlesRes.status === "ok" ? articlesRes.data.slice(0, 3) : [];
  const featured = services.filter((s) => s.featured);
  const shown = featured.length > 0 ? featured : services; // if staff feature none, show them all rather than an empty grid
  return (
    <>
      <section className="on-video relative isolate -mt-[3.8125rem] flex min-h-[100svh] flex-col overflow-hidden text-mist">
        <HeroVideo />
        <div className="pointer-events-none relative mx-auto flex w-full max-w-5xl flex-1 flex-col items-center justify-center px-5 pb-6 pt-24 text-center">
          <div className="hero-words relative z-10 flex flex-col items-center">
            <p className="rounded-full border border-white/30 bg-ink/60 px-4 py-1.5 text-sm backdrop-blur">Software, AI and digital transformation</p>
            <h1 className="mt-5 text-balance font-display text-4xl font-extrabold leading-[1.02] tracking-tight text-white sm:text-6xl lg:text-7xl">{copy.heroTitle || "Engineering the future. One solution at a time."}</h1>
            <p className="mt-4 max-w-2xl text-lg text-white">{copy.heroText || `From intelligent software and AI-powered systems to secure digital infrastructure, ${site.name} turns complex challenges into technology that works.`}</p>
          </div>
          {/* The network sits behind the words and above the video, centred on this gap. Hidden on phones, where it cannot fit. */}
          <div className="relative h-8 w-full md:h-44">
            <div className="absolute left-1/2 top-1/2 hidden aspect-[1366/720] w-[100vw] max-w-[1366px] -translate-x-1/2 -translate-y-1/2 md:block"><HeroNetwork /></div>
          </div>
          <div className="pointer-events-auto relative z-10 flex flex-wrap justify-center gap-3">
            <Link href="/start-a-project" data-track="hero" className="rounded-full bg-signal px-8 py-3.5 font-bold text-ink shadow-[0_0_32px_rgb(45_212_240/0.7)] hover:bg-white">Start a project</Link>
            <Link href="/#services" className="rounded-full border-2 border-white/60 bg-ink/70 px-8 py-3 font-semibold text-white backdrop-blur hover:bg-white/15">Explore our expertise</Link>
          </div>
        </div>
        <ul className="relative z-10 mx-auto grid w-full max-w-7xl gap-4 px-5 pb-8 md:grid-cols-[1fr_1.4fr_1fr] md:items-end">
          {heroCards.map((c) => (
            <li key={c.title}>
              <Link href={c.href} className={`block rounded-2xl border border-white/20 bg-white/10 p-5 text-left backdrop-blur-md transition-colors hover:bg-white/20 ${c.tall ? "md:py-8" : ""}`}>
                <span className="block font-display text-2xl text-white">{c.title}</span>
                <span className="mt-2 block text-sm text-white/80">{c.text}</span>
              </Link>
            </li>
          ))}
        </ul>
      </section>

      <CapabilitiesStrip publishedSlugs={services.map((s) => s.slug)} />

      <section id="services" className="mx-auto max-w-6xl scroll-mt-20 px-5 py-16">
        <h2 className="font-display text-3xl font-semibold">What we build</h2>
        <p className="mt-2 max-w-xl text-mist/70">One team, from first idea to maintained product. Pick one or combine them. <Link href="/services" className="text-signal underline underline-offset-2 hover:no-underline">See the full list</Link>.</p>
        <ul className="mt-8 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {shown.map((s) => (
            <li key={s.slug}>
              <Link href={`/services/${s.slug}`} className="block h-full rounded-2xl border border-edge bg-navy/40 p-5 transition hover:border-signal">
                <ServiceIcon slug={s.slug} />
                <h3 className="mt-4 font-display font-semibold">{s.title}</h3>
                <p className="mt-2 text-sm text-mist/70">{s.summary}</p>
              </Link>
            </li>
          ))}
        </ul>
      </section>

      {show("explorer") && (
      <section id="explorer" className="mx-auto max-w-6xl scroll-mt-20 px-5 py-16">
        <h2 className="font-display text-3xl font-semibold">Start from your challenge</h2>
        <p className="mb-8 mt-2 max-w-xl text-mist/70">Choose what sounds closest and see where we would begin.</p>
        <SolutionsExplorer services={services} />
        <p className="mt-8 text-sm text-mist/70">Want more detail? <Link className="text-signal underline" href="/project-builder">Build a full project brief</Link>.</p>
      </section>
      )}

      {show("industries") && (
      <section id="industries" className="mx-auto max-w-6xl scroll-mt-20 px-5 py-16">
        <h2 className="font-display text-3xl font-semibold">Where technology helps most</h2>
        <p className="mt-2 max-w-xl text-mist/70">Common needs by sector. These describe opportunities, not past client work.</p>
        <ul className="mt-8 grid gap-x-8 gap-y-5 sm:grid-cols-2">
          {industries.map((i) => (
            <li key={i.slug} className="border-l-2 border-edge pl-4">
              <Link href={`/industries/${i.slug}`} className="font-medium hover:text-signal">{i.name}</Link>
              <p className="text-sm text-mist/70">{i.note}</p>
            </li>
          ))}
        </ul>
      </section>
      )}

      {show("work") && projects.length > 0 && (
        <section id="work" aria-labelledby="work-heading" className="mx-auto max-w-6xl scroll-mt-20 px-5 py-16">
          <div className="flex flex-wrap items-end justify-between gap-3">
            <h2 id="work-heading" className="font-display text-3xl font-semibold">Selected work</h2>
            <Link href="/work" className="text-sm text-signal underline underline-offset-2 hover:no-underline">All our work</Link>
          </div>
          <ul className="mt-8 grid gap-5 md:grid-cols-3">
            {projects.map((p) => (
              <li key={p.slug}>
                <Link href={`/work/${p.slug}`} className="block h-full rounded-2xl border border-edge bg-navy/40 p-5 transition hover:border-signal">
                  <p className="text-xs text-signal">{designationLabel[p.designation]}{p.industrySlug && ` · ${industries.find((i) => i.slug === p.industrySlug)?.name ?? humanize(p.industrySlug)}`}</p>
                  <h3 className="mt-2 font-display font-semibold">{p.name}</h3>
                  {p.challenge && <p className="mt-2 line-clamp-3 text-sm text-mist/70">{p.challenge}</p>}
                </Link>
              </li>
            ))}
          </ul>
        </section>
      )}

      {show("process") && (
      <section id="process" className="mx-auto max-w-6xl scroll-mt-20 px-5 py-16">
        <h2 className="font-display text-3xl font-semibold">How we work</h2>
        <ol className="mt-8 grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          {processSteps.map(([t, d], i) => (
            <li key={t}><div className="step-line mb-4" aria-hidden="true" /><span className="text-xs text-signal">Step {i + 1}</span><h3 className="font-display font-semibold">{t}</h3><p className="mt-1 text-sm text-mist/70">{d}</p></li>
          ))}
        </ol>
      </section>
      )}

      {show("insights") && articles.length > 0 && (
        <section id="insights" aria-labelledby="insights-heading" className="mx-auto max-w-6xl scroll-mt-20 px-5 py-16">
          <div className="flex flex-wrap items-end justify-between gap-3">
            <h2 id="insights-heading" className="font-display text-3xl font-semibold">Latest insights</h2>
            <Link href="/insights" className="text-sm text-signal underline underline-offset-2 hover:no-underline">All insights</Link>
          </div>
          <ul className="mt-8 grid gap-5 md:grid-cols-3">
            {articles.map((a) => (
              <li key={a.slug}>
                <Link href={`/insights/${a.slug}`} className="block h-full rounded-2xl border border-edge bg-navy/40 p-5 transition hover:border-signal">
                  <p className="text-xs text-mist/60">{a.categoryName && <>{a.categoryName} · </>}{formatDate(a.publishedAt)} · {a.readingMinutes} min read</p>
                  <h3 className="mt-2 font-display font-semibold">{a.title}</h3>
                  {a.excerpt && <p className="mt-2 line-clamp-3 text-sm text-mist/70">{a.excerpt}</p>}
                </Link>
              </li>
            ))}
          </ul>
        </section>
      )}

      {show("technology") && (
      <section className="mx-auto max-w-6xl px-5 py-16">
        <h2 className="font-display text-3xl font-semibold">Technology we work with</h2>
        <p className="mt-2 max-w-xl text-mist/70">Examples of our capabilities. Not every project uses every tool.</p>
        <div className="mt-8 grid gap-6 sm:grid-cols-2 lg:grid-cols-3">
          {techGroups.map((g) => (
            <div key={g.group}><h3 className="font-display font-semibold">{g.group}</h3><p className="mt-1 text-sm text-mist/70">{g.items.join(", ")}</p></div>
          ))}
        </div>
      </section>
      )}

      <section className="blueprint mx-auto my-12 max-w-6xl rounded-3xl border border-edge px-5 py-20 text-center">
        <h2 className="font-display text-3xl font-semibold md:text-4xl">{copy.ctaTitle || "Have a challenge worth solving?"}</h2>
        <p className="mx-auto mt-3 max-w-xl text-mist/70">{copy.ctaText || "Let’s turn your ideas, operational challenges and ambitious plans into secure, scalable digital solutions."}</p>
        <div className="mt-8 flex flex-wrap justify-center gap-3"><Link href="/start-a-project" data-track="final-cta" className="rounded-full bg-signal px-7 py-3 font-medium text-ink hover:bg-white">Start a project</Link><ConsultLink className="rounded-full border border-edge px-7 py-3 hover:border-signal">Book a consultation</ConsultLink></div>
      </section>
    </>
  );
}
