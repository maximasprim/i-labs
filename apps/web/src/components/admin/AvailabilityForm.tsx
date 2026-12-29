"use client";
import { useMemo, useState } from "react";
import { DAYS, configToForm, formToConfig, type AvailabilityConfig, type AvailabilityForm as Form } from "@/lib/admin/availability";
import { timeZones } from "@/lib/consult";
import { inputCls } from "./ui";

export function AvailabilityForm({ initial }: { initial: AvailabilityConfig }) {
  const [f, setF] = useState<Form>(configToForm(initial));
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);
  const zones = useMemo(() => timeZones(), []);
  const set = <K extends keyof Form>(k: K, v: Form[K]) => setF((p) => ({ ...p, [k]: v }));

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setMsg(null);
    const r = formToConfig(f);
    if (!r.ok) { setMsg({ ok: false, text: r.error }); return; }
    setBusy(true);
    try {
      const res = await fetch("/api/admin/consultations/availability", { method: "PUT", headers: { "Content-Type": "application/json", "X-Requested-With": "pm-admin" }, body: JSON.stringify(r.config) });
      if (res.status === 401) { window.location.href = "/admin/login?expired=1"; return; }
      const json = await res.json().catch(() => ({}));
      setMsg(res.ok ? { ok: true, text: r.config.enabled ? "Saved. Visitors can now book the times above." : "Saved. Booking is switched off." } : { ok: false, text: json.error?.message ?? "Could not save." });
    } catch {
      setMsg({ ok: false, text: "Could not reach the server." });
    } finally {
      setBusy(false);
    }
  }

  const num = (id: string, label: string, key: "slotMinutes" | "minNoticeHours" | "maxDaysAhead" | "maxPerDay", help: string) => (
    <div className="text-sm"><label htmlFor={id}>{label}</label><input id={id} type="number" className={inputCls} value={f[key]} onChange={(e) => set(key, e.target.value)} aria-describedby={`${id}-h`} /><p id={`${id}-h`} className="mt-1 text-xs text-mist/60">{help}</p></div>
  );

  return (
    <form onSubmit={save} className="space-y-8">
      <label className="flex items-start gap-3 rounded-xl border border-edge p-4 text-sm">
        <input type="checkbox" className="mt-1" checked={f.enabled} onChange={(e) => set("enabled", e.target.checked)} />
        <span><strong>Let visitors book consultations</strong><br /><span className="text-mist/60">Off by default. Turn it on once the hours below are right.</span></span>
      </label>
      <div className="text-sm">
        <label htmlFor="av-tz">Your time zone</label>
        <input id="av-tz" list="av-zones" className={inputCls} value={f.timezone} onChange={(e) => set("timezone", e.target.value)} aria-describedby="av-tz-h" />
        <datalist id="av-zones">{zones.map((z) => <option key={z} value={z} />)}</datalist>
        <p id="av-tz-h" className="mt-1 text-xs text-mist/60">The hours below are in this zone. Visitors see them converted to their own. Daylight saving is handled automatically.</p>
      </div>
      <fieldset>
        <legend className="font-display text-lg font-semibold">Weekly hours</legend>
        <p className="mt-1 text-xs text-mist/60">Write time ranges like <code>09:00-12:30, 14:00-17:00</code>. Leave a day empty for a day off.</p>
        <div className="mt-3 grid gap-3 sm:grid-cols-2">
          {DAYS.map(([k, label]) => <div key={k} className="text-sm"><label htmlFor={`day-${k}`}>{label}</label><input id={`day-${k}`} className={inputCls} value={f.days[k] ?? ""} onChange={(e) => setF((p) => ({ ...p, days: { ...p.days, [k]: e.target.value } }))} placeholder="Day off" /></div>)}
        </div>
      </fieldset>
      <div className="grid gap-4 sm:grid-cols-2">
        {num("av-slot", "Length of a consultation (minutes)", "slotMinutes", "15 to 120, in steps of 5.")}
        {num("av-notice", "Minimum notice (hours)", "minNoticeHours", "Visitors cannot book sooner than this.")}
        {num("av-ahead", "Book up to this many days ahead", "maxDaysAhead", "1 to 90.")}
        {num("av-max", "Most consultations per day", "maxPerDay", "Protects your calendar.")}
      </div>
      <div className="text-sm">
        <label htmlFor="av-off">Days off (one per line, like 2026-12-25)</label>
        <textarea id="av-off" rows={3} className={inputCls} value={f.blackout} onChange={(e) => set("blackout", e.target.value)} />
      </div>
      {msg && <p role={msg.ok ? "status" : "alert"} className={`text-sm ${msg.ok ? "text-success" : "text-danger"}`}>{msg.text}</p>}
      <button disabled={busy} className="rounded-full bg-signal px-6 py-2.5 text-sm font-medium text-ink hover:bg-white disabled:opacity-60">{busy ? "Saving" : "Save availability"}</button>
    </form>
  );
}
