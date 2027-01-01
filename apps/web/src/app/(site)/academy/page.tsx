import type { Metadata } from "next";
import { instructorSlug } from "@/lib/instructor";
import { TrainingForm } from "./TrainingForm";

export const metadata: Metadata = { title: "Technology Academy", description: "Software, AI and security training for teams and individuals.", alternates: { canonical: "/academy" } };
export const dynamic = "force-dynamic";

type Course = { slug: string; title: string; summary: string; description: string; objectives: string[]; format: string; priceLabel: string; instructorName: string; instructorBio: string; sessions: { id: string; startsAt: string; location: string }[] };
const formats: Record<string, string> = { corporate: "Corporate", online: "Online", in_person: "In person", workshop: "Workshop" };
const when = (iso: string) => new Intl.DateTimeFormat("en-GB", { dateStyle: "medium", timeStyle: "short", timeZone: "Africa/Nairobi" }).format(new Date(iso)) + " (Nairobi time)";

async function courses(): Promise<Course[]> {
  try {
    const res = await fetch(`${process.env.API_BASE_URL ?? "http://localhost:8080"}/api/v1/training/courses`, { cache: "no-store", signal: AbortSignal.timeout(8000) });
    return res.ok ? (await res.json()).data : [];
  } catch { return []; }
}

export default async function Academy() {
  const list = await courses();
  return (
    <div className="mx-auto max-w-7xl px-5 py-16">
      <h1 className="font-display text-4xl font-semibold">Technology Academy</h1>
      <p className="mt-3 max-w-2xl text-mist/75">Software, AI and security training for teams and individuals.</p>
      <p className="mt-3 text-sm">Already have a place? <a className="underline" href="/portal/login?next=%2Fportal%2Flearning">Student sign in</a> or <a className="underline" href="/portal/signup?next=%2Fportal%2Flearning">create your account</a>.</p>
      {list.length === 0 && <p className="mt-8 text-mist/75">No courses are open for registration yet. You can still ask us for training below.</p>}
      <div className="mt-10 space-y-6">
        {list.map((c) => (
          <article key={c.slug} id={c.slug} className="rounded-2xl border border-edge bg-navy/40 p-6">
            <h2 className="font-display text-2xl font-semibold">{c.title}</h2>
            <p className="mt-1 text-sm text-signal">{formats[c.format]}{c.priceLabel && `, ${c.priceLabel}`}</p>
            <p className="mt-3 max-w-2xl">{c.summary}</p>
            {c.description && <p className="mt-3 max-w-2xl whitespace-pre-line text-sm text-mist/75">{c.description}</p>}
            {c.objectives.length > 0 && <><h3 className="mt-4 font-semibold">You will learn to</h3><ul className="mt-1 list-disc pl-5 text-sm">{c.objectives.map((o) => <li key={o}>{o}</li>)}</ul></>}
            {c.instructorName && <p className="mt-4 text-sm">Instructor: <a className="underline" href={`/academy/instructors/${instructorSlug(c.instructorName)}`}>{c.instructorName}</a>. {c.instructorBio}</p>}
            {c.sessions.length > 0 && <><h3 className="mt-4 font-semibold">Dates</h3><ul className="mt-1 text-sm">{c.sessions.map((s) => <li key={s.id}>{when(s.startsAt)}{s.location && `, ${s.location}`}</li>)}</ul></>}
          </article>
        ))}
      </div>
      <section aria-labelledby="register" className="mt-14">
        <h2 id="register" className="font-display text-2xl font-semibold">Register or ask for training</h2>
        <TrainingForm courses={list.map((c) => ({ slug: c.slug, title: c.title, sessions: c.sessions.map((s) => ({ id: s.id, label: when(s.startsAt) })) }))} />
      </section>
    </div>
  );
}
