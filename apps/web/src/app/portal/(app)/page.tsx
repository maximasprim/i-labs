import Link from "next/link";
import { portalFetch } from "@/lib/portal/api";
import { StatusBadge } from "@/components/portal/StatusBadge";
import { ProgressBar } from "@/components/portal/ProgressBar";
import { formatDate, projectStatusLabel } from "@/lib/portal/format";
import type { Project } from "@/lib/portal/types";

export const metadata = { title: "Your projects" };

export default async function Projects() {
  const r = await portalFetch<Project[]>("/projects");
  if (r.status !== "ok") return <p role="alert" className="text-mist/80">We could not load your projects just now. Reload this page in a moment.</p>;
  return (
    <>
      <h1 className="font-display text-3xl font-semibold">Your projects</h1>
      {r.data.length === 0 ? (
        <p className="mt-6 rounded-2xl border border-edge p-6 text-mist/80">There are no projects here yet. When your project team adds one, it will appear on this page.</p>
      ) : (
        <ul className="mt-8 grid gap-5 md:grid-cols-2">
          {r.data.map((p) => (
            <li key={p.id}>
              <Link href={`/portal/projects/${p.id}`} className="block h-full rounded-2xl border border-edge bg-navy/40 p-5 transition hover:border-signal">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <h2 className="font-display text-lg font-semibold">{p.name}</h2>
                  <StatusBadge status={p.status} label={projectStatusLabel[p.status]} />
                </div>
                <p className="mt-1 text-xs text-mist/60">{p.organizationName}</p>
                {p.summary && <p className="mt-3 line-clamp-2 text-sm text-mist/75">{p.summary}</p>}
                <div className="mt-4"><ProgressBar done={p.milestonesDone} total={p.milestonesTotal} /></div>
                {p.targetDate && <p className="mt-3 text-xs text-mist/70">Target date: {formatDate(p.targetDate)}</p>}
              </Link>
            </li>
          ))}
        </ul>
      )}
    </>
  );
}
