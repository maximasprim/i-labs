"use client";
import { useState } from "react";
import { useRouter } from "next/navigation";
import { inputCls } from "./ui";

export function ConsultationActions({ id, status }: { id: string; status: string }) {
  const router = useRouter();
  const [open, setOpen] = useState<"confirmed" | "cancelled" | null>(null);
  const [url, setUrl] = useState("");
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<string | null>(null);

  async function send(to: string, extra: Record<string, string> = {}) {
    setBusy(true); setMsg(null);
    try {
      const res = await fetch(`/api/admin/consultations/${id}`, { method: "PATCH", headers: { "Content-Type": "application/json", "X-Requested-With": "pm-admin" }, body: JSON.stringify({ status: to, ...extra }) });
      if (res.status === 401) { window.location.href = "/admin/login?expired=1"; return; }
      const json = await res.json().catch(() => ({}));
      if (res.ok) { setOpen(null); setUrl(""); setNote(""); router.refresh(); }
      else setMsg(json.error?.fields?.meetingUrl ?? json.error?.message ?? "Could not save.");
    } catch {
      setMsg("Could not reach the server.");
    } finally {
      setBusy(false);
    }
  }

  if (status !== "requested" && status !== "confirmed") return <span className="text-xs text-mist/70">No actions</span>;
  const btn = "rounded-full border px-3 py-1 text-xs disabled:opacity-50";
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap gap-2">
        {status === "requested" && <button type="button" disabled={busy} onClick={() => setOpen(open === "confirmed" ? null : "confirmed")} className={`${btn} border-signal hover:bg-navy`}>Confirm</button>}
        {status === "confirmed" && <button type="button" disabled={busy} onClick={() => send("completed")} className={`${btn} border-signal hover:bg-navy`}>Mark completed</button>}
        <button type="button" disabled={busy} onClick={() => setOpen(open === "cancelled" ? null : "cancelled")} className={`${btn} border-edge hover:border-danger`}>Cancel</button>
      </div>
      {open === "confirmed" && (
        <form onSubmit={(e) => { e.preventDefault(); send("confirmed", { meetingUrl: url }); }} className="space-y-2 text-xs">
          <label htmlFor={`url-${id}`}>Meeting link (optional, https). It is emailed to the visitor.</label>
          <input id={`url-${id}`} className={inputCls} value={url} onChange={(e) => setUrl(e.target.value)} placeholder="https://meet.example.com/..." />
          <button disabled={busy} className={`${btn} border-signal bg-signal text-ink`}>Confirm and email the visitor</button>
        </form>
      )}
      {open === "cancelled" && (
        <form onSubmit={(e) => { e.preventDefault(); send("cancelled", { note }); }} className="space-y-2 text-xs">
          <label htmlFor={`note-${id}`}>Internal note (optional, never sent to the visitor)</label>
          <input id={`note-${id}`} className={inputCls} maxLength={500} value={note} onChange={(e) => setNote(e.target.value)} />
          <button disabled={busy} className={`${btn} border-danger text-danger`}>Cancel and email the visitor</button>
        </form>
      )}
      {msg && <p role="alert" className="text-xs text-danger">{msg}</p>}
    </div>
  );
}
