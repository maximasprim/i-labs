"use client";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { portalSend } from "@/lib/portal/request";

/** Approving is a deliberate two-step action: it is recorded against you and cannot be undone by the project team. */
export function ApproveMilestone({ milestoneId, title }: { milestoneId: string; title: string }) {
  const router = useRouter();
  const [open, setOpen] = useState(false);
  const [comment, setComment] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function approve(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true); setError("");
    try {
      const r = await portalSend("POST", `/milestones/${milestoneId}/approve`, { comment: comment.trim() });
      if (!r) return;
      if (r.ok) { router.refresh(); return; }
      setError(r.json.error?.message ?? "Could not approve this milestone.");
      if (r.status === 409) router.refresh(); // someone else already approved it, or it changed: show the current state
    } catch {
      setError("We could not reach the server. Try again.");
    } finally {
      setBusy(false);
    }
  }

  if (!open) return <button type="button" onClick={() => setOpen(true)} aria-label={`Approve ${title}`} className="rounded-full bg-signal px-5 py-2 text-sm font-medium text-ink hover:bg-white">Approve</button>;
  return (
    <form onSubmit={approve} className="mt-3 max-w-lg space-y-3 rounded-xl border border-edge p-4" aria-label={`Approve ${title}`}>
      <p className="text-sm">You are approving <strong>{title}</strong>. This is recorded against your name and cannot be undone by the project team.</p>
      <div className="text-sm">
        <label htmlFor={`c-${milestoneId}`}>Comment (optional)</label>
        <textarea id={`c-${milestoneId}`} rows={3} maxLength={1000} value={comment} onChange={(e) => setComment(e.target.value)} className="mt-1 w-full rounded-lg border border-edge bg-navy px-3 py-2 text-sm text-white" />
      </div>
      {error && <p role="alert" className="text-sm text-danger">{error}</p>}
      <div className="flex gap-3">
        <button disabled={busy} className="rounded-full bg-signal px-5 py-2 text-sm font-medium text-ink hover:bg-white disabled:opacity-60">{busy ? "Approving…" : "Confirm approval"}</button>
        <button type="button" disabled={busy} onClick={() => { setOpen(false); setError(""); }} className="rounded-full border border-edge px-5 py-2 text-sm">Cancel</button>
      </div>
    </form>
  );
}
