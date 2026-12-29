import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { instructorSlug } from "@/lib/instructor";

export const metadata: Metadata = { title: "Instructor" };
export const dynamic = "force-dynamic";

type Course = { slug: string; title: string; summary: string; instructorName: string; instructorBio: string };

export default async function Instructor(props: { params: Promise<{ name: string }> }) {
  const name = decodeURIComponent((await props.params).name);
  const res = await fetch(`${process.env.API_BASE_URL ?? "http://localhost:8080"}/api/v1/training/courses`, { cache: "no-store", signal: AbortSignal.timeout(8000) });
  if (!res.ok) throw new Error("courses unavailable");
  const courses = ((await res.json()).data as Course[]).filter((c) => c.instructorName && instructorSlug(c.instructorName) === name);
  if (courses.length === 0) notFound();
  return (
    <div className="mx-auto max-w-3xl px-5 py-16">
      <h1 className="font-display text-4xl font-semibold">{courses[0].instructorName}</h1>
      <p className="mt-4 whitespace-pre-line text-mist/75">{courses.find((c) => c.instructorBio)?.instructorBio}</p>
      <h2 className="mt-10 font-display text-2xl font-semibold">Courses</h2>
      <ul className="mt-4 space-y-4">
        {courses.map((c) => <li key={c.slug}><Link className="font-semibold underline" href={`/academy#${c.slug}`}>{c.title}</Link><p className="text-sm">{c.summary}</p></li>)}
      </ul>
    </div>
  );
}
