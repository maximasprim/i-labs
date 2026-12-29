"use client";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { portalSend } from "@/lib/portal/request";
import { formatWhen } from "@/lib/portal/format";
import type { ProjectDetail } from "@/lib/portal/types";

const card = "rounded-2xl border border-edge p-5";
const field = "mt-1 w-full rounded-lg border border-edge bg-navy px-3 py-2 text-sm text-white";
const primary = "rounded-full bg-signal px-5 py-2 text-sm font-medium text-ink hover:bg-white disabled:opacity-60";

export function Collaboration({ project: p }: { project: ProjectDetail }) {
  const router = useRouter();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const { documents = [], messages = [], changeRequests = [] } = p;

  async function send(path: string, body: unknown) {
    setBusy(true); setError("");
    try {
      const r = await portalSend("POST", path, body, `/portal/projects/${p.id}`);
      if (!r) return false;
      if (!r.ok) setError(Object.values(r.json.error?.fields ?? {})[0] ?? r.json.error?.message ?? "That did not work.");
      router.refresh();
      return r.ok;
    } catch {
      setError("We could not reach the server. Try again.");
      return false;
    } finally { setBusy(false); }
  }
  const submit = (path: string) => async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const form = e.currentTarget;
    if (await send(path, Object.fromEntries(new FormData(form)))) form.reset();
  };

  return (
    <>
      {error && <p role="alert" className="sticky bottom-4 mt-6 rounded-lg border border-edge bg-navy p-3 text-sm text-danger">{error}</p>}
      <section aria-labelledby="doc-h" className="mt-12">
        <h2 id="doc-h" className="font-display text-2xl font-semibold">Documents</h2>
        {documents.length === 0 && <p className="mt-4 text-mist/75">No documents have been shared yet.</p>}
        <ul className="mt-5 space-y-4">
          {documents.map((d) => (
            <li key={d.id} className={card}>
              <h3 className="font-display font-semibold">{d.title}</h3>
              {d.description && <p className="mt-1 text-sm text-mist/80">{d.description}</p>}
              <a className="mt-2 inline-block text-sm underline" href={`/api/portal/documents/${d.id}/download`} download>Download {d.fileName}</a>
              {d.approvedAt && <p className="mt-2 text-sm text-mist/80">Approved by {d.approvedBy ?? "your team"} on {formatWhen(d.approvedAt)}.</p>}
              {d.canApprove && <button type="button" disabled={busy} className={`${primary} ml-4`} aria-label={`Approve ${d.title}`}
                onClick={() => { if (window.confirm(`Approve "${d.title}"? This is recorded against your name.`)) void send(`/documents/${d.id}/approve`, { comment: "" }); }}>Approve</button>}
            </li>
          ))}
        </ul>
      </section>

      <section aria-labelledby="msg-h" className="mt-12">
        <h2 id="msg-h" className="font-display text-2xl font-semibold">Discussion</h2>
        <ul className="mt-5 space-y-3">
          {messages.map((m) => (
            <li key={m.id} className={card}>
              <p className="text-xs text-mist/70">{m.authorName}{m.fromStaff ? " (PriMus)" : ""} · {formatWhen(m.createdAt)}</p>
              <p className="mt-2 whitespace-pre-line text-sm">{m.body}</p>
            </li>
          ))}
        </ul>
        <form onSubmit={submit(`/projects/${p.id}/messages`)} className="mt-4 max-w-xl space-y-3">
          <label className="block text-sm">New message<textarea name="body" required rows={3} maxLength={4000} className={field} /></label>
          <button disabled={busy} className={primary}>Send message</button>
        </form>
      </section>

      <section aria-labelledby="cr-h" className="mt-12">
        <h2 id="cr-h" className="font-display text-2xl font-semibold">Change requests</h2>
        <ul className="mt-5 space-y-4">
          {changeRequests.map((c) => (
            <li key={c.id} className={card}>
              <h3 className="font-display font-semibold">{c.title}</h3>
              <p className="text-xs text-mist/70">{c.status.replaceAll("_", " ")} · {c.requestedBy} · {formatWhen(c.createdAt)}</p>
              <p className="mt-2 whitespace-pre-line text-sm text-mist/80">{c.description}</p>
              {c.staffResponse && <p className="mt-2 text-sm">Response: {c.staffResponse}</p>}
              {c.canWithdraw && <button type="button" disabled={busy} onClick={() => void send(`/change-requests/${c.id}/withdraw`, {})} aria-label={`Withdraw ${c.title}`} className="mt-3 text-sm underline">Withdraw</button>}
            </li>
          ))}
        </ul>
        <form onSubmit={submit(`/projects/${p.id}/change-requests`)} className="mt-4 max-w-xl space-y-3">
          <label className="block text-sm">What should change?<input name="title" required maxLength={150} className={field} /></label>
          <label className="block text-sm">Details<textarea name="description" required rows={3} maxLength={4000} className={field} /></label>
          <button disabled={busy} className={primary}>Request change</button>
        </form>
      </section>
    </>
  );
}
