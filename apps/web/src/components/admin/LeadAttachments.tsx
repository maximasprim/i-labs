"use client";
import { AttachmentText } from "./AttachmentText";
import { useState } from "react";
import { useRouter } from "next/navigation";
import { formatBytes } from "@/lib/uploads";
import { formatDateTime } from "@/lib/admin/format";

export type Attachment = { id: string; name: string; kind: string; size: number; createdAt: string };

const labels: Record<string, string> = { pdf: "PDF", png: "PNG image", jpeg: "JPEG image", txt: "Text", docx: "Word", xlsx: "Excel" };

/**
 * Files the visitor attached. Everything about them comes from a stranger, so names are shown as plain text and files are only ever
 * offered as downloads (the server sends them so that nothing inside can run). Downloads are recorded on the lead's activity list.
 * Erasing is for owners and admins; the server enforces that, this only hides the button from people who cannot use it.
 */
export function LeadAttachments({ attachments, role }: { attachments: Attachment[]; role: string }) {
  const router = useRouter();
  const canErase = role === "owner" || role === "admin";
  const [confirming, setConfirming] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<string | null>(null);

  async function erase(a: Attachment) {
    setBusy(true); setMsg(null);
    try {
      const res = await fetch(`/api/admin/uploads/${a.id}/erase`, { method: "POST", headers: { "Content-Type": "application/json", "X-Requested-With": "pm-admin" }, body: "{}" });
      if (res.status === 401) { window.location.href = "/admin/login?expired=1"; return; }
      if (res.ok) { setConfirming(null); router.refresh(); return; }
      const json = await res.json().catch(() => ({}));
      setMsg(res.status === 403 ? "Only owners and admins can erase files." : json.error?.message ?? "Could not erase this file.");
    } catch {
      setMsg("Could not reach the server.");
    } finally {
      setBusy(false);
    }
  }

  if (attachments.length === 0) return <p className="mt-3 text-sm text-mist/60">No files attached.</p>;
  return (
    <div>
      <ul className="mt-3 space-y-3">
        {attachments.map((a) => (
          <li key={a.id} className="rounded-xl border border-edge p-3 text-sm">
            <p className="break-words font-medium">{a.name}</p>
            <p className="text-xs text-mist/60">{labels[a.kind] ?? a.kind} · {formatBytes(a.size)} · received {formatDateTime(a.createdAt)}</p>
            <div className="mt-2 flex flex-wrap items-center gap-2">
              <a href={`/api/admin/uploads/${a.id}/download`} rel="nofollow" aria-label={`Download ${a.name}`} className="rounded-full border border-edge px-4 py-1.5 text-xs text-signal hover:border-signal">Download</a>
              <AttachmentText id={a.id} name={a.name} />
              {canErase && confirming !== a.id && (
                <button type="button" onClick={() => { setConfirming(a.id); setMsg(null); }} aria-label={`Erase ${a.name}`} className="rounded-full border border-edge px-4 py-1.5 text-xs hover:border-danger">Erase</button>
              )}
            </div>
            {canErase && confirming === a.id && (
              <div role="group" aria-label={`Confirm erasing ${a.name}`} className="mt-3 space-y-2 rounded-xl border border-danger/50 p-3 text-xs">
                <p>This permanently deletes the file and cannot be undone. The lead stays.</p>
                <div className="flex gap-2">
                  <button type="button" disabled={busy} onClick={() => erase(a)} className="rounded-full border border-danger bg-danger/20 px-4 py-1.5 disabled:opacity-50">{busy ? "Erasing…" : "Yes, erase it"}</button>
                  <button type="button" disabled={busy} onClick={() => setConfirming(null)} className="rounded-full border border-edge px-4 py-1.5 disabled:opacity-50">Keep it</button>
                </div>
              </div>
            )}
          </li>
        ))}
      </ul>
      {msg && <p role="alert" className="mt-2 text-xs text-danger">{msg}</p>}
    </div>
  );
}
