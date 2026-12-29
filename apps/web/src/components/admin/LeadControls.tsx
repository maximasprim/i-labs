"use client";
import { useState } from "react";
import { useRouter } from "next/navigation";
import { leadStatuses, toInputDateTime } from "@/lib/admin/format";
import { inputCls } from "./ui";

type Staff = { id: string; name: string };
type Lead = { id: string; status: string; assignedTo: string | null; followUpAt: string | null };

async function call(method: string, path: string, body: unknown) {
  const res = await fetch(`/api/admin/${path}`, { method, headers: { "Content-Type": "application/json", "X-Requested-With": "pm-admin" }, body: JSON.stringify(body) });
  if (res.status === 401) { window.location.href = "/admin/login?expired=1"; }
  return { ok: res.ok, json: await res.json().catch(() => ({})) };
}

export function LeadControls({ lead, staff, meId, role }: { lead: Lead; staff: Staff[]; meId: string; role: string }) {
  const router = useRouter();
  const [status, setStatus] = useState(lead.status);
  const [assigned, setAssigned] = useState(lead.assignedTo ?? "");
  const [follow, setFollow] = useState(toInputDateTime(lead.followUpAt));
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);
  // Sales staff may only take a lead for themselves; the API enforces this too.
  const assignable = role === "sales" ? staff.filter((s) => s.id === meId) : staff;

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true); setMsg(null);
    const { ok, json } = await call("PATCH", `leads/${lead.id}`, {
      status, assignedTo: assigned || null, followUpAt: follow ? new Date(`${follow}:00Z`).toISOString() : null,
    });
    setBusy(false);
    setMsg(ok ? { ok: true, text: "Saved." } : { ok: false, text: json.error?.message ?? "Could not save." });
    if (ok) router.refresh();
  }

  return (
    <form onSubmit={save} className="grid gap-4 sm:grid-cols-3">
      <div className="text-sm"><label htmlFor="lc-status">Status</label>
        <select id="lc-status" className={inputCls} value={status} onChange={(e) => setStatus(e.target.value)}>{leadStatuses.map((s) => <option key={s} value={s}>{s}</option>)}</select></div>
      <div className="text-sm"><label htmlFor="lc-assignee">Assigned to</label>
        <select id="lc-assignee" className={inputCls} value={assigned} onChange={(e) => setAssigned(e.target.value)}>
          <option value="">Unassigned</option>
          {assignable.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
          {assigned && !assignable.some((s) => s.id === assigned) && <option value={assigned}>Current assignee</option>}
        </select></div>
      <div className="text-sm"><label htmlFor="lc-follow">Follow up (UTC)</label>
        <input id="lc-follow" type="datetime-local" className={inputCls} value={follow} onChange={(e) => setFollow(e.target.value)} /></div>
      <div className="flex items-center gap-4 sm:col-span-3">
        <button disabled={busy} className="rounded-full bg-signal px-5 py-2 text-sm font-medium text-ink hover:bg-white disabled:opacity-60">{busy ? "Saving" : "Save"}</button>
        {msg && <p role={msg.ok ? "status" : "alert"} className={`text-sm ${msg.ok ? "text-success" : "text-danger"}`}>{msg.text}</p>}
      </div>
    </form>
  );
}

export function NoteForm({ leadId }: { leadId: string }) {
  const router = useRouter();
  const [body, setBody] = useState("");
  const [msg, setMsg] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function add(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true); setMsg(null);
    const { ok, json } = await call("POST", `leads/${leadId}/notes`, { body });
    setBusy(false);
    if (ok) { setBody(""); router.refresh(); } else setMsg(json.error?.message ?? "Could not add the note.");
  }

  return (
    <form onSubmit={add} className="space-y-3">
      <label htmlFor="note-body" className="block text-sm">Add an internal note</label>
      <textarea id="note-body" rows={3} className={inputCls} value={body} onChange={(e) => setBody(e.target.value)} />
      {msg && <p role="alert" className="text-sm text-danger">{msg}</p>}
      <button disabled={busy || !body.trim()} className="rounded-full border border-signal px-5 py-2 text-sm hover:bg-navy disabled:opacity-50">{busy ? "Adding" : "Add note"}</button>
    </form>
  );
}
