import type { Metadata } from "next";
import { portalFetch } from "@/lib/portal/api";
import { CompleteButton, type Question } from "./CompleteButton";

export const metadata: Metadata = { title: "My courses" };
export const dynamic = "force-dynamic";

type Course = { title: string; certificate?: string | null; lessons: { id: string; module?: string; resourceUrl?: string; title: string; body: string; completed: boolean; questions: Question[] }[] };

export default async function Learning() {
  const r = await portalFetch<Course[]>("/learning");
  return (
    <main className="mx-auto max-w-3xl px-5 py-12">
      <h1 className="font-display text-3xl font-semibold">My courses</h1>
      {r.status !== "ok" && <p role="alert" className="mt-4">We could not load your courses. Reload this page in a moment.</p>}
      {r.status === "ok" && r.data.length === 0 && <p className="mt-4 text-mist/80">You are not enrolled on a course yet. We enrol you once your place is confirmed.</p>}
      {r.status === "ok" && r.data.map((c) => (
        <section key={c.title} className="mt-10">
          <h2 className="font-display text-2xl font-semibold">{c.title}</h2>
          <p className="mt-1 text-sm text-mist/70">{c.lessons.filter((l) => l.completed).length} of {c.lessons.length} lessons complete</p>
          {c.certificate && <p className="mt-2"><a className="underline" href={`/certificates/${c.certificate}`}>View your certificate</a></p>}
          {[...new Set(c.lessons.map((l) => l.module ?? ""))].map((m) => (
            <div key={m}>
              {m && <h3 className="mt-6 font-semibold">{m}</h3>}
              {c.lessons.filter((l) => (l.module ?? "") === m).map((l) => (
            <details key={l.id} className="mt-3 rounded-2xl border border-edge p-4">
              <summary className="cursor-pointer font-semibold">{l.title}{l.completed && " (complete)"}</summary>
              <p className="mt-3 whitespace-pre-line">{l.body}</p>
              {l.resourceUrl && <p className="mt-2"><a className="underline" href={l.resourceUrl} target="_blank" rel="noopener noreferrer">Download the material for {l.title}</a></p>}
              {!l.completed && <CompleteButton id={l.id} title={l.title} questions={l.questions} />}
            </details>
              ))}
            </div>
          ))}
        </section>
      ))}
      <form action="/api/portal/logout" method="post" className="mt-10"><button className="text-sm underline">Sign out</button></form>
    </main>
  );
}
