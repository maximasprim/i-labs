"use client";
import { useState } from "react";
import { useRouter } from "next/navigation";
import { Badge, inputCls } from "./ui";
import { formatDateTime } from "@/lib/admin/format";

export type Factor = { key: string; label: string; points: number; max: number; reason: string };
export type Scoring = {
  score: number | null; band: string; effective: string; complexity: string; factors: Factor[]; scoredAt: string | null;
  override: { band: string; reason: string; by: string; at: string } | null;
};

export function PriorityPanel({ leadId, scoring }: { leadId: string; scoring: Scoring }) {
  const router = useRouter();
  const [band, setBand] = useState<string>(scoring.override?.band ?? (scoring.band || "medium"));
  const [reason, setReason] = useState("");
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  async function save(next: string | null) {
    setBusy(true); setMsg(null);
    try {
      const res = await fetch(`/api/admin/leads/${leadId}/priority`, {
        method: "PUT", headers: { "Content-Type": "application/json", "X-Requested-With": "pm-admin" },
        body: JSON.stringify(next === null ? { band: null } : { band: next, reason }),
      });
      if (res.status === 401) { window.location.href = "/admin/login?expired=1"; return; }
      const json = await res.json().catch(() => ({}));
      if (res.ok) { setMsg({ ok: true, text: next === null ? "Override removed." : "Priority updated." }); setReason(""); router.refresh(); }
      else setMsg({ ok: false, text: json.error?.fields?.reason ?? json.error?.message ?? "Could not save." });
    } catch {
      setMsg({ ok: false, text: "Could not reach the server." });
    } finally {
      setBusy(false);
    }
  }

  return (
    <section aria-labelledby="priority-title">
      <h2 id="priority-title" className="font-display text-xl font-semibold">Priority</h2>
      <p className="mt-3 flex flex-wrap items-center gap-3 text-sm">
        <Badge value={scoring.effective || "low"} />
        <span className="text-mist/80">{scoring.score === null ? "Not scored yet" : `Score ${scoring.score} out of 100`}</span>
        {scoring.complexity && <span className="text-mist/60">Project size: {scoring.complexity}</span>}
      </p>
      {scoring.override && (
        <p role="note" className="mt-3 rounded-lg border border-warn/40 p-3 text-xs text-mist/85">
          Set to <strong>{scoring.override.band}</strong> by {scoring.override.by} on {formatDateTime(scoring.override.at)}: {scoring.override.reason}. The calculated priority is {scoring.band}.
        </p>
      )}
      <p className="mt-3 text-xs text-mist/60">Based only on what was requested, never on who the person is. Points below show how it was calculated.</p>
      <ul className="mt-3 space-y-2">
        {scoring.factors.map((f) => (
          <li key={f.key} className="text-xs">
            <div className="flex justify-between gap-3"><span>{f.label}</span><span className="text-mist/60">{f.points} / {f.max}</span></div>
            <div aria-hidden="true" className="mt-1 h-1.5 rounded bg-edge"><div className="h-1.5 rounded bg-signal" style={{ width: `${f.max ? Math.round((f.points / f.max) * 100) : 0}%` }} /></div>
            <p className="mt-1 text-mist/60">{f.reason}</p>
          </li>
        ))}
      </ul>

      <form onSubmit={(e) => { e.preventDefault(); save(band); }} className="mt-5 space-y-3 border-t border-edge/60 pt-4">
        <h3 className="text-sm font-medium">Change the priority</h3>
        <div className="text-sm"><label htmlFor="pp-band">Priority</label>
          <select id="pp-band" className={inputCls} value={band} onChange={(e) => setBand(e.target.value)}><option value="high">High</option><option value="medium">Medium</option><option value="low">Low</option></select></div>
        <div className="text-sm"><label htmlFor="pp-reason">Why? (required, shown to the team)</label>
          <textarea id="pp-reason" rows={2} maxLength={500} className={inputCls} value={reason} onChange={(e) => setReason(e.target.value)} /></div>
        {msg && <p role={msg.ok ? "status" : "alert"} className={`text-xs ${msg.ok ? "text-success" : "text-danger"}`}>{msg.text}</p>}
        <div className="flex flex-wrap gap-3">
          <button disabled={busy || reason.trim().length < 3} className="rounded-full bg-signal px-4 py-1.5 text-sm font-medium text-ink hover:bg-white disabled:opacity-50">Apply override</button>
          {scoring.override && <button type="button" disabled={busy} onClick={() => save(null)} className="rounded-full border border-edge px-4 py-1.5 text-sm hover:border-signal disabled:opacity-50">Remove override</button>}
        </div>
      </form>
    </section>
  );
}
