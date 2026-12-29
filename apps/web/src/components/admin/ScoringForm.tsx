"use client";
import { useState } from "react";
import { inputCls } from "./ui";

export type ScoringConfig = {
  consultation: number; budget: Record<string, number>; timeline: Record<string, number>; detailedMessage: number; hasBrief: number;
  serviceChosen: number; organization: number; directContact: number; highFrom: number; mediumFrom: number;
};
const simple: { key: keyof ScoringConfig; label: string; help: string }[] = [
  { key: "consultation", label: "Asked for a consultation", help: "The visitor chose to request a consultation." },
  { key: "hasBrief", label: "Completed the project builder", help: "A structured brief shows more thought than a short message." },
  { key: "detailedMessage", label: "Detailed description", help: "The visitor wrote at least 300 characters about their project." },
  { key: "serviceChosen", label: "Chose a service or project type", help: "They said what kind of project it is." },
  { key: "organization", label: "Named an organization", help: "Only whether one was named, never which one. Set to 0 if you prefer to ignore it." },
  { key: "directContact", label: "Prefers a call or WhatsApp", help: "They asked to be contacted directly." },
];

export function ScoringForm({ initial, defaults }: { initial: ScoringConfig; defaults: ScoringConfig }) {
  const [cfg, setCfg] = useState<ScoringConfig>(initial);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);
  const num = (v: string) => (v === "" ? 0 : Number(v));
  const setSimple = (k: keyof ScoringConfig, v: string) => setCfg((c) => ({ ...c, [k]: num(v) }));
  const setMap = (m: "budget" | "timeline", label: string, v: string) => setCfg((c) => ({ ...c, [m]: { ...c[m], [label]: num(v) } }));

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true); setMsg(null);
    try {
      const res = await fetch("/api/admin/scoring", { method: "PUT", headers: { "Content-Type": "application/json", "X-Requested-With": "pm-admin" }, body: JSON.stringify(cfg) });
      if (res.status === 401) { window.location.href = "/admin/login?expired=1"; return; }
      const json = await res.json().catch(() => ({}));
      if (res.ok) setMsg({ ok: true, text: `Saved. ${json.data.rescored} lead${json.data.rescored === 1 ? " was" : "s were"} rescored.` });
      else setMsg({ ok: false, text: json.error?.message ?? "Could not save." });
    } catch {
      setMsg({ ok: false, text: "Could not reach the server." });
    } finally {
      setBusy(false);
    }
  }

  const field = (id: string, label: string, value: number, onChange: (v: string) => void, help?: string) => (
    <div key={id} className="text-sm">
      <label htmlFor={id}>{label}</label>
      <input id={id} type="number" min={0} max={100} value={value} onChange={(e) => onChange(e.target.value)} className={inputCls} aria-describedby={help ? `${id}-help` : undefined} />
      {help && <p id={`${id}-help`} className="mt-1 text-xs text-mist/60">{help}</p>}
    </div>
  );

  return (
    <form onSubmit={save} className="space-y-8">
      <fieldset><legend className="font-display text-lg font-semibold">Points for each signal</legend>
        <div className="mt-3 grid gap-4 sm:grid-cols-2">{simple.map((s) => field(`s-${s.key}`, s.label, cfg[s.key] as number, (v) => setSimple(s.key, v), s.help))}</div></fieldset>
      <fieldset><legend className="font-display text-lg font-semibold">Budget preference</legend>
        <div className="mt-3 grid gap-4 sm:grid-cols-2">{Object.entries(cfg.budget).map(([l, v]) => field(`b-${l}`, l, v, (x) => setMap("budget", l, x)))}</div></fieldset>
      <fieldset><legend className="font-display text-lg font-semibold">Timeline preference</legend>
        <div className="mt-3 grid gap-4 sm:grid-cols-2">{Object.entries(cfg.timeline).map(([l, v]) => field(`t-${l}`, l, v, (x) => setMap("timeline", l, x)))}</div></fieldset>
      <fieldset><legend className="font-display text-lg font-semibold">Priority bands</legend>
        <div className="mt-3 grid gap-4 sm:grid-cols-2">
          {field("high-from", "High from this score", cfg.highFrom, (v) => setSimple("highFrom", v))}
          {field("medium-from", "Medium from this score", cfg.mediumFrom, (v) => setSimple("mediumFrom", v), "Anything below this is Low.")}
        </div></fieldset>
      {msg && <p role={msg.ok ? "status" : "alert"} className={`text-sm ${msg.ok ? "text-success" : "text-danger"}`}>{msg.text}</p>}
      <div className="flex flex-wrap gap-3">
        <button disabled={busy} className="rounded-full bg-signal px-6 py-2.5 text-sm font-medium text-ink hover:bg-white disabled:opacity-60">{busy ? "Saving and rescoring" : "Save and rescore all leads"}</button>
        <button type="button" onClick={() => setCfg(defaults)} className="rounded-full border border-edge px-6 py-2.5 text-sm hover:border-signal">Reset to defaults</button>
      </div>
    </form>
  );
}
