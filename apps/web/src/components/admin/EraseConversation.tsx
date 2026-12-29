"use client";
import { useState } from "react";
import { useRouter } from "next/navigation";

/** Permanently deletes one saved conversation. Asks first, and says plainly when it could not. */
export function EraseConversation({ id }: { id: string }) {
  const router = useRouter();
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<string | null>(null);

  async function erase() {
    setBusy(true); setMsg(null);
    try {
      const res = await fetch(`/api/admin/conversations/${id}/erase`, { method: "POST", headers: { "Content-Type": "application/json", "X-Requested-With": "pm-admin" }, body: "{}" });
      if (res.status === 401) { window.location.href = "/admin/login?expired=1"; return; }
      if (res.ok) { router.push("/admin/conversations"); router.refresh(); return; }
      const json = await res.json().catch(() => ({}));
      setMsg(res.status === 403 ? "Only owners and admins can erase conversations." : json.error?.message ?? "Could not erase this conversation.");
    } catch {
      setMsg("Could not reach the server.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-2">
      {!confirming ? (
        <button type="button" onClick={() => setConfirming(true)} className="rounded-full border border-edge px-4 py-1.5 text-sm hover:border-danger">Erase this conversation</button>
      ) : (
        <div role="group" aria-label="Confirm erasing" className="space-y-2 rounded-xl border border-danger/50 p-3 text-sm">
          <p>This permanently deletes the conversation and cannot be undone.</p>
          <div className="flex gap-2">
            <button type="button" disabled={busy} onClick={erase} className="rounded-full border border-danger bg-danger/20 px-4 py-1.5 disabled:opacity-50">{busy ? "Erasing…" : "Yes, erase it"}</button>
            <button type="button" disabled={busy} onClick={() => setConfirming(false)} className="rounded-full border border-edge px-4 py-1.5 disabled:opacity-50">Keep it</button>
          </div>
        </div>
      )}
      {msg && <p role="alert" className="text-xs text-danger">{msg}</p>}
    </div>
  );
}
