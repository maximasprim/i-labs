import type { Metadata } from "next";
import { adminFetch } from "@/lib/admin/api";
import { Forbidden, Unavailable } from "@/components/admin/ui";
import { TeamManager, type Member } from "@/components/admin/TeamManager";

export const metadata: Metadata = { title: "Team" };
export const dynamic = "force-dynamic";

export default async function Team() {
  const [r, me] = await Promise.all([adminFetch<Member[]>("/team"), adminFetch<{ id: string; role: string }>("/me")]);
  if (r.status === "forbidden") return <Forbidden />;
  if (r.status !== "ok" || me.status !== "ok") return <Unavailable />;
  return (
    <div className="max-w-5xl">
      <h1 className="font-display text-3xl font-semibold">Team</h1>
      <p className="mt-3 max-w-2xl text-mist/75">Who can sign in to this dashboard, and what they can do. Changes apply on the person&apos;s very next request. Every change is recorded in the audit log.</p>
      <ul className="mt-4 grid gap-2 text-xs text-mist/60 sm:grid-cols-2">
        <li><strong className="text-mist/80">Owner:</strong> everything, including managing admins and owners.</li>
        <li><strong className="text-mist/80">Admin:</strong> leads, content, settings, and managing editors and sales staff.</li>
        <li><strong className="text-mist/80">Editor:</strong> articles, projects and products.</li>
        <li><strong className="text-mist/80">Sales:</strong> leads, consultations and reports.</li>
      </ul>
      <p className="mt-3 text-xs text-mist/60">There must always be at least one active owner, and nobody can change their own access.</p>
      <div className="mt-8"><TeamManager members={r.data} meId={me.data.id} meRole={me.data.role} /></div>
    </div>
  );
}
