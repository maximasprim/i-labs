"use client";
import { useState } from "react";
import { useRouter } from "next/navigation";
import { Badge, inputCls } from "./ui";
import { formatDateTime } from "@/lib/admin/format";

export type Member = { id: string; email: string; fullName: string; role: string; isActive: boolean; createdAt: string; lastActive: string | null };
const ALL_ROLES = ["owner", "admin", "editor", "sales", "project_manager"];
const LIMITED = ["editor", "sales", "project_manager"];
const roleHelp: Record<string, string> = {
  owner: "Everything, including managing admins and owners.", admin: "Leads, content, settings and managing editors, sales staff and project managers.",
  editor: "Articles, projects and products only.", sales: "Leads, consultations and reports.",
  project_manager: "Client organizations, projects, milestones and progress updates. No leads and no website content.",
};

/** Mirrors the server's rules so people are not offered things that will be refused. The server enforces them. */
const rolesFor = (viewerRole: string) => (viewerRole === "owner" ? ALL_ROLES : LIMITED);
const canManage = (viewerRole: string, viewerId: string, m: Member) => m.id !== viewerId && (viewerRole === "owner" || (viewerRole === "admin" && LIMITED.includes(m.role)));

async function call(method: string, path: string, body: unknown) {
  const res = await fetch(`/api/admin/${path}`, { method, headers: { "Content-Type": "application/json", "X-Requested-With": "pm-admin" }, body: JSON.stringify(body) });
  if (res.status === 401) window.location.href = "/admin/login?expired=1";
  return { ok: res.ok, json: await res.json().catch(() => ({})) };
}

export function TeamManager({ members, meId, meRole }: { members: Member[]; meId: string; meRole: string }) {
  const router = useRouter();
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [confirming, setConfirming] = useState<string | null>(null);
  const [email, setEmail] = useState(""); const [name, setName] = useState(""); const [role, setRole] = useState("sales");
  const roles = rolesFor(meRole);

  async function change(m: Member, body: Record<string, unknown>, done: string) {
    setBusy(m.id); setMsg(null);
    const { ok, json } = await call("PATCH", `team/${m.id}`, body);
    setBusy(null); setConfirming(null);
    if (ok) { setMsg({ ok: true, text: done }); router.refresh(); } else setMsg({ ok: false, text: json.error?.message ?? "Could not save." });
  }

  async function add(e: React.FormEvent) {
    e.preventDefault();
    setBusy("add"); setMsg(null);
    const { ok, json } = await call("POST", "team", { email, fullName: name, role });
    setBusy(null);
    if (ok) { setMsg({ ok: true, text: `${name} now has ${role} access.` }); setEmail(""); setName(""); router.refresh(); }
    else setMsg({ ok: false, text: json.error?.fields?.email ?? json.error?.message ?? "Could not add them." });
  }

  return (
    <div>
      {msg && <p role={msg.ok ? "status" : "alert"} className={`mb-4 text-sm ${msg.ok ? "text-success" : "text-danger"}`}>{msg.text}</p>}
      <div className="overflow-x-auto">
        <table className="w-full min-w-[760px] text-left text-sm">
          <caption className="sr-only">Team members</caption>
          <thead className="text-xs text-mist/60"><tr><th className="py-2 pr-4">Person</th><th className="pr-4">Role</th><th className="pr-4">Status</th><th className="pr-4">Last active</th><th>Actions</th></tr></thead>
          <tbody>
            {members.map((m) => {
              const manage = canManage(meRole, meId, m);
              return (
                <tr key={m.id} className="border-t border-edge/50 align-top">
                  <td className="py-3 pr-4">{m.fullName}{m.id === meId && <span className="ml-2 text-xs text-signal">You</span>}<br /><span className="text-xs text-mist/60">{m.email}</span></td>
                  <td className="pr-4">
                    {manage ? (
                      <select aria-label={`Role for ${m.fullName}`} className={inputCls} value={m.role} disabled={busy === m.id} onChange={(e) => change(m, { role: e.target.value }, `${m.fullName} is now ${e.target.value}.`)}>
                        {(roles.includes(m.role) ? roles : [m.role, ...roles]).map((r) => <option key={r} value={r}>{r}</option>)}
                      </select>
                    ) : <Badge value={m.role} />}
                  </td>
                  <td className="pr-4"><span className={m.isActive ? "text-success" : "text-mist/60"}>{m.isActive ? "Active" : "Deactivated"}</span></td>
                  <td className="pr-4 text-xs text-mist/60">{m.lastActive ? formatDateTime(m.lastActive) : "No activity yet"}</td>
                  <td>
                    {!manage ? <span className="text-xs text-mist/70">{m.id === meId ? "Ask another owner to change your access" : "Managed by an owner"}</span> : confirming === m.id ? (
                      <div role="group" aria-label={`Confirm deactivating ${m.fullName}`} className="space-y-2 text-xs">
                        <p>Deactivate {m.fullName}? They lose access on their next request.</p>
                        <div className="flex gap-2">
                          <button type="button" disabled={busy === m.id} onClick={() => change(m, { isActive: false }, `${m.fullName} was deactivated.`)} className="rounded-full border border-danger px-3 py-1 text-danger">Yes, deactivate</button>
                          <button type="button" onClick={() => setConfirming(null)} className="rounded-full border border-edge px-3 py-1">Keep access</button>
                        </div>
                      </div>
                    ) : m.isActive ? (
                      <button type="button" disabled={busy === m.id} onClick={() => setConfirming(m.id)} className="rounded-full border border-edge px-3 py-1 text-xs hover:border-danger" aria-label={`Deactivate ${m.fullName}`}>Deactivate</button>
                    ) : (
                      <button type="button" disabled={busy === m.id} onClick={() => change(m, { isActive: true }, `${m.fullName} was reactivated.`)} className="rounded-full border border-signal px-3 py-1 text-xs hover:bg-navy" aria-label={`Reactivate ${m.fullName}`}>Reactivate</button>
                    )}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>

      <section aria-labelledby="add-title" className="mt-10 max-w-xl">
        <h2 id="add-title" className="font-display text-xl font-semibold">Add a team member</h2>
        <p className="mt-2 text-xs text-mist/60">First invite them in Supabase (Authentication), so they have a sign-in account. Then give them access here using the email they sign in with.</p>
        <form onSubmit={add} className="mt-4 space-y-4">
          <div className="text-sm"><label htmlFor="tm-email">Email they sign in with</label><input id="tm-email" type="email" className={inputCls} value={email} onChange={(e) => setEmail(e.target.value)} required /></div>
          <div className="text-sm"><label htmlFor="tm-name">Full name</label><input id="tm-name" className={inputCls} value={name} onChange={(e) => setName(e.target.value)} required minLength={2} /></div>
          <div className="text-sm"><label htmlFor="tm-role">Role</label>
            <select id="tm-role" className={inputCls} value={role} onChange={(e) => setRole(e.target.value)}>{roles.map((r) => <option key={r} value={r}>{r}</option>)}</select>
            <p className="mt-1 text-xs text-mist/60">{roleHelp[role]}</p></div>
          <button disabled={busy === "add"} className="rounded-full bg-signal px-5 py-2 text-sm font-medium text-ink hover:bg-white disabled:opacity-60">{busy === "add" ? "Adding" : "Give access"}</button>
        </form>
      </section>
    </div>
  );
}
