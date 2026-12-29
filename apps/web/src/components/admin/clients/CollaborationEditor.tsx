"use client";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { adminSend, message } from "@/lib/admin/request";
import { formatWhen } from "@/lib/portal/format";
import type { StaffProjectDetail } from "@/lib/admin/clients";
import { inputCls } from "../ui";

const btn = "rounded-full bg-signal px-5 py-2 text-sm font-medium text-ink hover:bg-white disabled:opacity-60";
const small = "rounded-full border border-edge px-3 py-1 text-xs hover:border-signal disabled:opacity-60";
const card = "rounded-2xl border border-edge p-5";
const h2 = "font-display text-2xl font-semibold";

export function CollaborationEditor({ project: p }: { project: StaffProjectDetail }) {
  const router = useRouter();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const { documents = [], messages = [], changeRequests = [] } = p;

  async function send(method: "POST" | "PATCH" | "DELETE", path: string, body?: unknown) {
    setBusy(true); setError("");
    try {
      const r = await adminSend(method, path, body);
      if (!r) return false;
      if (!r.ok) setError(Object.values(r.json.error?.fields ?? {})[0] ?? message(r, "That did not work."));
      router.refresh();
      return r.ok;
    } catch { setError("Could not reach the server."); return false; } finally { setBusy(false); }
  }

  async function upload(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = e.currentTarget;
    setBusy(true); setError("");
    try {
      const res = await fetch(`/api/admin/portal/projects/${p.id}/documents`, { method: "POST", headers: { "X-Requested-With": "pm-admin" }, body: new FormData(form) });
      if (res.status === 401) { window.location.href = "/admin/login?expired=1"; return; }
      if (res.ok) form.reset();
      else setError((await res.json().catch(() => ({}))).error?.message ?? "Could not upload the file.");
      router.refresh();
    } catch { setError("Could not reach the server."); } finally { setBusy(false); }
  }

  return (
    <>
      {error && <p role="alert" className="sticky bottom-4 rounded-lg border border-edge bg-navy p-3 text-sm text-danger">{error}</p>}
      <section aria-labelledby="doc-h">
        <h2 id="doc-h" className={h2}>Documents</h2>
        <ul className="mt-4 space-y-3">
          {documents.map((d) => (
            <li key={d.id} className={card}>
              <p className="font-semibold">{d.title}</p>
              <p className="text-xs text-mist/70">{d.approvedAt ? `Approved by ${d.approvedBy ?? "the client"}` : d.shared ? "Visible to the client" : "Hidden from the client"}{d.requiresApproval && !d.approvedAt ? " · needs approval" : ""}</p>
              <div className="mt-3 flex flex-wrap gap-2">
                <a className={small} href={`/api/admin/portal/documents/${d.id}/download`} download>Download {d.fileName}</a>
                {!d.approvedAt && <>
                  <button type="button" disabled={busy} className={small} aria-label={`${d.shared ? "Hide" : "Share"} ${d.title}`} onClick={() => void send("PATCH", `/portal/documents/${d.id}`, { shared: !d.shared })}>{d.shared ? "Hide" : "Share"}</button>
                  <button type="button" disabled={busy} className={small} aria-label={`Delete ${d.title}`} onClick={() => { if (window.confirm(`Delete "${d.title}"? This cannot be undone.`)) void send("DELETE", `/portal/documents/${d.id}`); }}>Delete</button>
                </>}
              </div>
            </li>
          ))}
        </ul>
        <form onSubmit={upload} className={`${card} mt-4 max-w-xl space-y-3 text-sm`}>
          <label className="block">File<input type="file" name="file" required className="mt-1 block" /></label>
          <label className="block">Title (optional)<input name="title" maxLength={160} className={inputCls} /></label>
          <label className="flex gap-2"><input type="checkbox" name="requiresApproval" value="true" />Client must approve it</label>
          <label className="flex gap-2"><input type="checkbox" name="share" value="true" />Share with the client now</label>
          <button disabled={busy} className={btn}>Upload</button>
        </form>
      </section>

      <section aria-labelledby="msg-h">
        <h2 id="msg-h" className={h2}>Discussion</h2>
        <ul className="mt-4 space-y-3">
          {messages.map((m) => <li key={m.id} className={card}><p className="text-xs text-mist/70">{m.authorName}{m.fromStaff ? " (staff)" : " (client)"} · {formatWhen(m.createdAt)}</p><p className="mt-2 whitespace-pre-line text-sm">{m.body}</p></li>)}
        </ul>
        <form className="mt-4 max-w-xl space-y-3" onSubmit={async (e) => { e.preventDefault(); const f = e.currentTarget; if (await send("POST", `/portal/projects/${p.id}/messages`, Object.fromEntries(new FormData(f)))) f.reset(); }}>
          <label className="block text-sm">Reply to the client<textarea name="body" required rows={3} maxLength={4000} className={inputCls} /></label>
          <button disabled={busy} className={btn}>Send reply</button>
        </form>
      </section>

      <section aria-labelledby="cr-h">
        <h2 id="cr-h" className={h2}>Change requests</h2>
        {changeRequests.length === 0 && <p className="mt-4 text-sm text-mist/75">None yet.</p>}
        <ul className="mt-4 space-y-3">
          {changeRequests.map((c) => (
            <li key={c.id} className={card}>
              <p className="font-semibold">{c.title}</p>
              <p className="text-xs text-mist/70">{c.status.replaceAll("_", " ")} · {c.requestedBy}</p>
              <p className="mt-2 whitespace-pre-line text-sm">{c.description}</p>
              {c.staffResponse && <p className="mt-2 text-sm">Response: {c.staffResponse}</p>}
              {(c.status === "submitted" || c.status === "under_review") && (
                <form className="mt-3 max-w-xl space-y-2" onSubmit={(e) => { e.preventDefault(); const s = (e.nativeEvent as SubmitEvent).submitter as HTMLButtonElement; void send("PATCH", `/portal/change-requests/${c.id}`, { status: s.value, response: new FormData(e.currentTarget).get("response") }); }}>
                  <label className="block text-sm">Response (required to decline)<textarea name="response" rows={2} maxLength={2000} className={inputCls} /></label>
                  <div className="flex gap-2">
                    {[["under_review", "Mark under review"], ["accepted", "Accept"], ["declined", "Decline"]].map(([v, label]) => <button key={v} value={v} disabled={busy} className={small}>{label}</button>)}
                  </div>
                </form>
              )}
            </li>
          ))}
        </ul>
      </section>
    </>
  );
}
