"use client";
import { useRouter } from "next/navigation";
import { useId, useState } from "react";
import { adminSend, fieldsOf, message } from "@/lib/admin/request";
import { inputCls } from "../ui";
import type { Org } from "@/lib/admin/clients";

const btn = "rounded-full bg-signal px-5 py-2 text-sm font-medium text-ink hover:bg-white disabled:opacity-60";

export function OrgCreateForm() {
  const router = useRouter();
  const id = useId();
  const [name, setName] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);

  async function create(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true); setErr("");
    try {
      const r = await adminSend("POST", "/portal/organizations", { name });
      if (!r) return;
      if (r.ok) { router.push(`/admin/clients/${(r.json.data as Org).id}`); return; }
      setErr(fieldsOf(r).name ?? message(r, "Could not add the organization."));
    } catch { setErr("Could not reach the server."); } finally { setBusy(false); }
  }
  return (
    <form onSubmit={create} className="flex flex-wrap items-end gap-3" noValidate>
      <div className="min-w-64 flex-1 text-sm">
        <label htmlFor={id}>New client organization</label>
        <input id={id} value={name} onChange={(e) => setName(e.target.value)} maxLength={120} required aria-invalid={!!err} aria-describedby={err ? `${id}-e` : undefined} className={inputCls} placeholder="Acme Clinics Ltd" />
        {err && <p id={`${id}-e`} role="alert" className="mt-1 text-xs text-danger">{err}</p>}
      </div>
      <button disabled={busy} className={btn}>{busy ? "Adding…" : "Add organization"}</button>
    </form>
  );
}

export function OrgEditForm({ org }: { org: Org }) {
  const router = useRouter();
  const id = useId();
  const [name, setName] = useState(org.name);
  const [status, setStatus] = useState(org.status);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true); setMsg(null);
    try {
      const r = await adminSend("PATCH", `/portal/organizations/${org.id}`, { name, status });
      if (!r) return;
      if (r.ok) { setMsg({ ok: true, text: "Saved." }); router.refresh(); return; }
      setMsg({ ok: false, text: fieldsOf(r).name ?? fieldsOf(r).status ?? message(r, "Could not save.") });
    } catch { setMsg({ ok: false, text: "Could not reach the server." }); } finally { setBusy(false); }
  }
  return (
    <form onSubmit={save} className="space-y-4" noValidate>
      <div className="text-sm"><label htmlFor={`${id}n`}>Name</label><input id={`${id}n`} value={name} onChange={(e) => setName(e.target.value)} maxLength={120} className={inputCls} /></div>
      <div className="text-sm">
        <label htmlFor={`${id}s`}>Status</label>
        <select id={`${id}s`} value={status} onChange={(e) => setStatus(e.target.value as Org["status"])} className={inputCls} aria-describedby={`${id}h`}>
          <option value="active">Active</option><option value="archived">Archived</option>
        </select>
        <p id={`${id}h`} className="mt-1 text-xs text-mist/60">Archiving takes effect at once: its members stop seeing their projects and cannot approve anything. Nothing is deleted.</p>
      </div>
      <div className="flex items-center gap-4">
        <button disabled={busy} className={btn}>{busy ? "Saving…" : "Save"}</button>
        <p role={msg && !msg.ok ? "alert" : "status"} className={`text-sm ${msg ? (msg.ok ? "text-success" : "text-danger") : ""}`}>{msg?.text}</p>
      </div>
    </form>
  );
}
