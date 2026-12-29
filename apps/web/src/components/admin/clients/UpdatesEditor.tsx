"use client";
import { useRouter } from "next/navigation";
import { useId, useState } from "react";
import { adminSend, fieldsOf, message } from "@/lib/admin/request";
import { inputCls } from "../ui";
import { formatWhen } from "@/lib/portal/format";
import type { StaffUpdate } from "@/lib/admin/clients";

const btn = "rounded-full bg-signal px-5 py-2 text-sm font-medium text-ink hover:bg-white disabled:opacity-60";
const small = "rounded-full border border-edge px-3 py-1 text-xs hover:border-signal disabled:opacity-60";

function Compose({ projectId }: { projectId: string }) {
  const router = useRouter();
  const id = useId();
  const [title, setTitle] = useState("");
  const [body, setBody] = useState("");
  const [errs, setErrs] = useState<Record<string, string>>({});
  const [top, setTop] = useState("");
  const [busy, setBusy] = useState(false);
  async function post(publish: boolean) {
    setBusy(true); setErrs({}); setTop("");
    try {
      const r = await adminSend("POST", `/portal/projects/${projectId}/updates`, { title, body, publish });
      if (!r) return;
      if (r.ok) { setTitle(""); setBody(""); router.refresh(); return; }
      setErrs(fieldsOf(r)); setTop(message(r, "Could not save the update."));
    } catch { setTop("Could not reach the server."); } finally { setBusy(false); }
  }
  return (
    <form onSubmit={(e) => { e.preventDefault(); void post(false); }} className="space-y-4 rounded-2xl border border-edge p-5" noValidate aria-labelledby={`${id}h`}>
      <h3 id={`${id}h`} className="font-display font-semibold">Write a progress update</h3>
      <div className="text-sm"><label htmlFor={`${id}t`}>Title</label><input id={`${id}t`} value={title} onChange={(e) => setTitle(e.target.value)} maxLength={160} aria-invalid={!!errs.title} className={inputCls} />{errs.title && <p role="alert" className="mt-1 text-xs text-danger">{errs.title}</p>}</div>
      <div className="text-sm"><label htmlFor={`${id}b`}>Update</label><textarea id={`${id}b`} rows={5} value={body} onChange={(e) => setBody(e.target.value)} maxLength={5000} aria-invalid={!!errs.body} className={inputCls} />{errs.body && <p role="alert" className="mt-1 text-xs text-danger">{errs.body}</p>}</div>
      <p className="text-xs text-mist/70">A draft is visible only to staff. Clients see an update once you publish it, and you can take it back to draft at any time.</p>
      {top && <p role="alert" className="text-sm text-danger">{top}</p>}
      <div className="flex gap-3"><button disabled={busy} className="rounded-full border border-edge px-5 py-2 text-sm hover:border-signal disabled:opacity-60">Save as draft</button><button type="button" disabled={busy} onClick={() => void post(true)} className={btn}>Publish now</button></div>
    </form>
  );
}

function UpdateRow({ u }: { u: StaffUpdate }) {
  const router = useRouter();
  const id = useId();
  const [editing, setEditing] = useState(false);
  const [title, setTitle] = useState(u.title);
  const [body, setBody] = useState(u.body);
  const [errs, setErrs] = useState<Record<string, string>>({});
  const [top, setTop] = useState("");
  const [busy, setBusy] = useState(false);
  const published = u.publishedAt !== null;
  async function patch(p: Record<string, unknown>, done?: () => void) {
    setBusy(true); setErrs({}); setTop("");
    try {
      const r = await adminSend("PATCH", `/portal/updates/${u.id}`, p);
      if (!r) return;
      if (r.ok) { done?.(); router.refresh(); return; }
      setErrs(fieldsOf(r)); setTop(message(r, "Could not save."));
    } catch { setTop("Could not reach the server."); } finally { setBusy(false); }
  }
  return (
    <li className="rounded-2xl border border-edge p-5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="font-display font-semibold">{u.title}</h3>
        <span className={`rounded-full border px-2.5 py-0.5 text-xs font-medium ${published ? "border-success/60 text-success" : "border-warn/60 text-warn"}`}>{published ? `Published ${formatWhen(u.publishedAt)}` : "Draft: not visible to the client"}</span>
      </div>
      {!editing && <p className="mt-2 whitespace-pre-line text-sm text-mist/80">{u.body}</p>}
      {editing && (
        <form onSubmit={(e) => { e.preventDefault(); void patch({ title, body }, () => setEditing(false)); }} className="mt-3 space-y-3" noValidate aria-label={`Edit ${u.title}`}>
          <div className="text-sm"><label htmlFor={`${id}t`}>Title</label><input id={`${id}t`} value={title} onChange={(e) => setTitle(e.target.value)} maxLength={160} aria-invalid={!!errs.title} className={inputCls} />{errs.title && <p role="alert" className="mt-1 text-xs text-danger">{errs.title}</p>}</div>
          <div className="text-sm"><label htmlFor={`${id}b`}>Update</label><textarea id={`${id}b`} rows={5} value={body} onChange={(e) => setBody(e.target.value)} maxLength={5000} aria-invalid={!!errs.body} className={inputCls} />{errs.body && <p role="alert" className="mt-1 text-xs text-danger">{errs.body}</p>}</div>
          <div className="flex gap-3"><button disabled={busy} className={btn}>Save</button><button type="button" onClick={() => { setEditing(false); setTitle(u.title); setBody(u.body); }} className="rounded-full border border-edge px-5 py-2 text-sm">Cancel</button></div>
        </form>
      )}
      <div className="mt-3 flex flex-wrap gap-2">
        {!editing && <button type="button" onClick={() => setEditing(true)} aria-label={`Edit ${u.title}`} className={small}>Edit</button>}
        {published
          ? <button type="button" disabled={busy} onClick={() => void patch({ publish: false })} aria-label={`Take back ${u.title} to draft`} className={small}>Take back to draft</button>
          : <button type="button" disabled={busy} onClick={() => void patch({ publish: true })} aria-label={`Publish ${u.title}`} className={small}>Publish</button>}
      </div>
      {top && <p role="alert" className="mt-2 text-sm text-danger">{top}</p>}
    </li>
  );
}

export function UpdatesEditor({ projectId, updates }: { projectId: string; updates: StaffUpdate[] }) {
  return (
    <div className="space-y-5">
      {updates.length === 0 ? <p className="text-sm text-mist/70">No updates yet.</p> : <ul className="space-y-4">{updates.map((u) => <UpdateRow key={u.id} u={u} />)}</ul>}
      <Compose projectId={projectId} />
    </div>
  );
}
