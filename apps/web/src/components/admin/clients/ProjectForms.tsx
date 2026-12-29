"use client";
import { useRouter } from "next/navigation";
import { useId, useState } from "react";
import { adminSend, fieldsOf, message } from "@/lib/admin/request";
import { inputCls } from "../ui";
import { projectStatusLabel } from "@/lib/portal/format";
import { blankToNull, projectStatuses, type Manager, type StaffProject } from "@/lib/admin/clients";
import type { ProjectStatus } from "@/lib/portal/types";

const btn = "rounded-full bg-signal px-5 py-2 text-sm font-medium text-ink hover:bg-white disabled:opacity-60";

type Values = { name: string; summary: string; status: ProjectStatus; startsOn: string; targetDate: string; managerId: string };

function Fields({ v, set, managers, errs, id }: { v: Values; set: (p: Partial<Values>) => void; managers: Manager[]; errs: Record<string, string>; id: string }) {
  const err = (k: string) => errs[k] && <p id={`${id}-${k}`} role="alert" className="mt-1 text-xs text-danger">{errs[k]}</p>;
  const d = (k: string) => (errs[k] ? `${id}-${k}` : undefined);
  return (
    <>
      <div className="text-sm"><label htmlFor={`${id}n`}>Project name</label><input id={`${id}n`} value={v.name} onChange={(e) => set({ name: e.target.value })} maxLength={160} required aria-invalid={!!errs.name} aria-describedby={d("name")} className={inputCls} />{err("name")}</div>
      <div className="text-sm"><label htmlFor={`${id}m`}>Summary the client sees (optional)</label><textarea id={`${id}m`} rows={3} value={v.summary} onChange={(e) => set({ summary: e.target.value })} maxLength={2000} aria-invalid={!!errs.summary} aria-describedby={d("summary")} className={inputCls} />{err("summary")}</div>
      <div className="grid gap-4 sm:grid-cols-2">
        <div className="text-sm"><label htmlFor={`${id}s`}>Status</label><select id={`${id}s`} value={v.status} onChange={(e) => set({ status: e.target.value as ProjectStatus })} className={inputCls}>{projectStatuses.map((s) => <option key={s} value={s}>{projectStatusLabel[s]}</option>)}</select>{err("status")}</div>
        <div className="text-sm"><label htmlFor={`${id}g`}>Project manager</label><select id={`${id}g`} value={v.managerId} onChange={(e) => set({ managerId: e.target.value })} aria-describedby={d("managerId")} className={inputCls}><option value="">None</option>{managers.map((m) => <option key={m.id} value={m.id}>{m.name}</option>)}</select>{err("managerId")}</div>
        <div className="text-sm"><label htmlFor={`${id}a`}>Start date</label><input id={`${id}a`} type="date" value={v.startsOn} onChange={(e) => set({ startsOn: e.target.value })} aria-invalid={!!errs.startsOn} aria-describedby={d("startsOn")} className={inputCls} />{err("startsOn")}</div>
        <div className="text-sm"><label htmlFor={`${id}t`}>Target date</label><input id={`${id}t`} type="date" value={v.targetDate} onChange={(e) => set({ targetDate: e.target.value })} aria-invalid={!!errs.targetDate} aria-describedby={d("targetDate")} className={inputCls} />{err("targetDate")}</div>
      </div>
    </>
  );
}

export function NewProjectForm({ orgId, managers, disabled }: { orgId: string; managers: Manager[]; disabled: boolean }) {
  const router = useRouter();
  const id = useId();
  const [v, setV] = useState<Values>({ name: "", summary: "", status: "planning", startsOn: "", targetDate: "", managerId: "" });
  const [errs, setErrs] = useState<Record<string, string>>({});
  const [top, setTop] = useState("");
  const [busy, setBusy] = useState(false);

  async function create(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true); setErrs({}); setTop("");
    try {
      const r = await adminSend("POST", "/portal/projects", { organizationId: orgId, name: v.name, summary: v.summary, status: v.status, startsOn: blankToNull(v.startsOn), targetDate: blankToNull(v.targetDate), managerId: blankToNull(v.managerId) });
      if (!r) return;
      if (r.ok) { router.push(`/admin/clients/projects/${(r.json.data as StaffProject).id}`); return; }
      setErrs(fieldsOf(r)); setTop(message(r, "Could not create the project."));
    } catch { setTop("Could not reach the server."); } finally { setBusy(false); }
  }
  if (disabled) return <p className="text-sm text-mist/70">This organization is archived. Make it active to add projects.</p>;
  return (
    <form onSubmit={create} className="space-y-4" noValidate>
      <Fields v={v} set={(p) => setV({ ...v, ...p })} managers={managers} errs={errs} id={id} />
      {top && <p role="alert" className="text-sm text-danger">{top}</p>}
      <button disabled={busy} className={btn}>{busy ? "Creating…" : "Create project"}</button>
    </form>
  );
}

export function ProjectEditor({ project, managers }: { project: StaffProject; managers: Manager[] }) {
  const router = useRouter();
  const id = useId();
  const [v, setV] = useState<Values>({ name: project.name, summary: project.summary, status: project.status, startsOn: project.startsOn ?? "", targetDate: project.targetDate ?? "", managerId: project.managerId ?? "" });
  const [errs, setErrs] = useState<Record<string, string>>({});
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true); setErrs({}); setMsg(null);
    try {
      // an empty string clears a date or the manager
      const r = await adminSend("PATCH", `/portal/projects/${project.id}`, { name: v.name, summary: v.summary, status: v.status, startsOn: v.startsOn, targetDate: v.targetDate, managerId: v.managerId });
      if (!r) return;
      if (r.ok) { setMsg({ ok: true, text: "Saved. Clients see the change straight away." }); router.refresh(); return; }
      setErrs(fieldsOf(r)); setMsg({ ok: false, text: message(r, "Could not save.") });
    } catch { setMsg({ ok: false, text: "Could not reach the server." }); } finally { setBusy(false); }
  }
  return (
    <form onSubmit={save} className="space-y-4" noValidate>
      <Fields v={v} set={(p) => setV({ ...v, ...p })} managers={managers} errs={errs} id={id} />
      <div className="flex items-center gap-4">
        <button disabled={busy} className={btn}>{busy ? "Saving…" : "Save project"}</button>
        <p role={msg && !msg.ok ? "alert" : "status"} className={`text-sm ${msg ? (msg.ok ? "text-success" : "text-danger") : ""}`}>{msg?.text}</p>
      </div>
    </form>
  );
}
