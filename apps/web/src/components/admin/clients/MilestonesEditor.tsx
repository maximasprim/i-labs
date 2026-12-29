"use client";
import { useRouter } from "next/navigation";
import { useId, useState } from "react";
import { adminSend, fieldsOf, message } from "@/lib/admin/request";
import { inputCls } from "../ui";
import { formatDate, formatWhen, staffMilestoneLabel } from "@/lib/portal/format";
import { StatusBadge } from "@/components/portal/StatusBadge";
import { blankToNull, statusesFor, type StaffMilestone } from "@/lib/admin/clients";
import type { MilestoneStatus } from "@/lib/portal/types";

const btn = "rounded-full bg-signal px-5 py-2 text-sm font-medium text-ink hover:bg-white disabled:opacity-60";
const small = "rounded-full border border-edge px-3 py-1 text-xs hover:border-signal disabled:opacity-60";

type V = { title: string; description: string; dueOn: string; status: Exclude<MilestoneStatus, "approved">; requiresApproval: boolean };

function MilestoneFields({ v, set, errs, id }: { v: V; set: (p: Partial<V>) => void; errs: Record<string, string>; id: string }) {
  const options = statusesFor(v.requiresApproval);
  const err = (k: string) => errs[k] && <p id={`${id}-${k}`} role="alert" className="mt-1 text-xs text-danger">{errs[k]}</p>;
  return (
    <>
      <div className="text-sm"><label htmlFor={`${id}t`}>Title</label><input id={`${id}t`} value={v.title} onChange={(e) => set({ title: e.target.value })} maxLength={160} required aria-invalid={!!errs.title} aria-describedby={errs.title ? `${id}-title` : undefined} className={inputCls} />{err("title")}</div>
      <div className="text-sm"><label htmlFor={`${id}d`}>Description the client sees (optional)</label><textarea id={`${id}d`} rows={2} value={v.description} onChange={(e) => set({ description: e.target.value })} maxLength={2000} className={inputCls} />{err("description")}</div>
      <div className="grid gap-4 sm:grid-cols-2">
        <div className="text-sm"><label htmlFor={`${id}o`}>Due date</label><input id={`${id}o`} type="date" value={v.dueOn} onChange={(e) => set({ dueOn: e.target.value })} className={inputCls} />{err("dueOn")}</div>
        <div className="text-sm"><label htmlFor={`${id}s`}>Status</label>
          <select id={`${id}s`} value={options.includes(v.status) ? v.status : "upcoming"} onChange={(e) => set({ status: e.target.value as V["status"] })} className={inputCls}>{options.map((s) => <option key={s} value={s}>{staffMilestoneLabel[s]}</option>)}</select>{err("status")}
        </div>
      </div>
      <label className="flex items-center gap-2 text-sm"><input type="checkbox" checked={v.requiresApproval} onChange={(e) => set({ requiresApproval: e.target.checked, ...(e.target.checked ? {} : v.status === "awaiting_approval" ? { status: "in_progress" } : {}) })} /> The client must approve this milestone</label>
    </>
  );
}

function AddMilestone({ projectId }: { projectId: string }) {
  const router = useRouter();
  const id = useId();
  const blank: V = { title: "", description: "", dueOn: "", status: "upcoming", requiresApproval: false };
  const [v, setV] = useState<V>(blank);
  const [errs, setErrs] = useState<Record<string, string>>({});
  const [top, setTop] = useState("");
  const [busy, setBusy] = useState(false);
  async function add(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true); setErrs({}); setTop("");
    try {
      const r = await adminSend("POST", `/portal/projects/${projectId}/milestones`, { title: v.title, description: v.description, dueOn: blankToNull(v.dueOn), status: v.status, requiresApproval: v.requiresApproval });
      if (!r) return;
      if (r.ok) { setV(blank); router.refresh(); return; }
      setErrs(fieldsOf(r)); setTop(message(r, "Could not add the milestone."));
    } catch { setTop("Could not reach the server."); } finally { setBusy(false); }
  }
  return (
    <form onSubmit={add} className="space-y-4 rounded-2xl border border-edge p-5" noValidate aria-labelledby={`${id}h`}>
      <h3 id={`${id}h`} className="font-display font-semibold">Add a milestone</h3>
      <MilestoneFields v={v} set={(p) => setV({ ...v, ...p })} errs={errs} id={id} />
      {top && <p role="alert" className="text-sm text-danger">{top}</p>}
      <button disabled={busy} className={btn}>{busy ? "Adding…" : "Add milestone"}</button>
    </form>
  );
}

function MilestoneRow({ m }: { m: StaffMilestone }) {
  const router = useRouter();
  const id = useId();
  const [editing, setEditing] = useState(false);
  const [v, setV] = useState<V>({ title: m.title, description: m.description, dueOn: m.dueOn ?? "", status: m.status === "approved" ? "done" : m.status, requiresApproval: m.requiresApproval });
  const [errs, setErrs] = useState<Record<string, string>>({});
  const [top, setTop] = useState("");
  const [busy, setBusy] = useState(false);
  const locked = m.status === "approved";

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true); setErrs({}); setTop("");
    try {
      const r = await adminSend("PATCH", `/portal/milestones/${m.id}`, { title: v.title, description: v.description, dueOn: v.dueOn, status: v.status, requiresApproval: v.requiresApproval });
      if (!r) return;
      if (r.ok) { setEditing(false); router.refresh(); return; }
      setErrs(fieldsOf(r)); setTop(message(r, "Could not save."));
    } catch { setTop("Could not reach the server."); } finally { setBusy(false); }
  }
  async function remove() {
    if (!window.confirm(`Delete the milestone "${m.title}"? This cannot be undone.`)) return;
    setBusy(true); setTop("");
    try {
      const r = await adminSend("DELETE", `/portal/milestones/${m.id}`);
      if (!r) return;
      if (r.ok) router.refresh(); else setTop(message(r, "Could not delete."));
    } catch { setTop("Could not reach the server."); } finally { setBusy(false); }
  }

  return (
    <li className="rounded-2xl border border-edge p-5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="font-display font-semibold">{m.title}</h3>
        <StatusBadge status={m.status} label={staffMilestoneLabel[m.status]} />
      </div>
      <p className="mt-1 text-xs text-mist/70">{m.dueOn ? `Due ${formatDate(m.dueOn)}` : "No due date"}{m.requiresApproval ? " · needs client approval" : ""}</p>
      {locked && <p className="mt-2 text-sm text-mist/80">Approved by <strong>{m.approvedBy ?? "the client"}</strong>{m.approvedAt ? ` on ${formatWhen(m.approvedAt)}` : ""}{m.approvalComment ? `. Comment: “${m.approvalComment}”` : ""}. An approved milestone is a record, so it cannot be changed or deleted.</p>}
      {!locked && !editing && (
        <div className="mt-3 flex gap-2">
          <button type="button" onClick={() => setEditing(true)} aria-label={`Edit ${m.title}`} className={small}>Edit</button>
          <button type="button" disabled={busy} onClick={remove} aria-label={`Delete ${m.title}`} className={small}>Delete</button>
        </div>
      )}
      {editing && (
        <form onSubmit={save} className="mt-4 space-y-4" noValidate aria-label={`Edit ${m.title}`}>
          <MilestoneFields v={v} set={(p) => setV({ ...v, ...p })} errs={errs} id={id} />
          <div className="flex gap-3"><button disabled={busy} className={btn}>{busy ? "Saving…" : "Save"}</button><button type="button" onClick={() => { setEditing(false); setErrs({}); setTop(""); }} className="rounded-full border border-edge px-5 py-2 text-sm">Cancel</button></div>
        </form>
      )}
      {top && <p role="alert" className="mt-2 text-sm text-danger">{top}</p>}
    </li>
  );
}

export function MilestonesEditor({ projectId, milestones }: { projectId: string; milestones: StaffMilestone[] }) {
  return (
    <div className="space-y-5">
      {milestones.length === 0 ? <p className="text-sm text-mist/70">No milestones yet.</p> : <ol className="space-y-4">{milestones.map((m) => <MilestoneRow key={m.id} m={m} />)}</ol>}
      <AddMilestone projectId={projectId} />
    </div>
  );
}
