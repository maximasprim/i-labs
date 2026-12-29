"use client";
import { track } from "@/lib/analytics";
import Link from "next/link";
import { useCallback, useEffect, useMemo, useState } from "react";
import { detectTimeZone, fullIn, groupSlots, isValidTimeZone, timeZones } from "@/lib/consult";

type Config = { enabled: boolean; businessTimezone?: string; slotMinutes?: number };
const field = "mt-1 w-full rounded-lg border border-edge bg-navy px-3 py-2.5 text-sm text-white placeholder:text-mist/70";

export function ConsultationBooker() {
  const [config, setConfig] = useState<Config | null>(null);
  const [tz, setTz] = useState("UTC");
  const [slots, setSlots] = useState<string[] | null>(null);
  const [loadError, setLoadError] = useState(false);
  const [day, setDay] = useState<string | null>(null);
  const [chosen, setChosen] = useState<string | null>(null);
  const [name, setName] = useState(""); const [mail, setMail] = useState(""); const [topic, setTopic] = useState("");
  const [consent, setConsent] = useState(false); const [website, setWebsite] = useState("");
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [message, setMessage] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState<{ reference: string; startsAt: string } | null>(null);
  const zones = useMemo(() => timeZones(), []);

  const loadSlots = useCallback(async () => {
    setLoadError(false);
    const from = new Date(), to = new Date(Date.now() + 13 * 86400000);
    const ymd = (d: Date) => d.toISOString().slice(0, 10);
    try {
      const res = await fetch(`/api/consultations/slots?from=${ymd(from)}&to=${ymd(to)}`);
      const json = await res.json();
      if (!res.ok) throw new Error("load");
      setSlots(json.data.slots as string[]);
    } catch { setLoadError(true); setSlots([]); }
  }, []);

  useEffect(() => {
    setTz(detectTimeZone());
    fetch("/api/consultations/config").then((r) => r.json()).then((j) => { setConfig(j.data); if (j.data?.enabled) loadSlots(); }).catch(() => setConfig({ enabled: false }));
  }, [loadSlots]);

  const days = useMemo(() => (slots ? groupSlots(slots, tz) : []), [slots, tz]);
  useEffect(() => { // keep the selection valid when the time zone or the list of times changes
    if (!days.some((d) => d.key === day)) setDay(days[0]?.key ?? null);
    if (chosen && !slots?.includes(chosen)) setChosen(null);
  }, [days, day, chosen, slots]);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true); setErrors({}); setMessage(null);
    try {
      const res = await fetch("/api/consultations", { method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ fullName: name, email: mail, topic, startsAt: chosen ?? "", timezone: tz, consent, website }) });
      const json = await res.json().catch(() => ({}));
      if (res.ok) { track("consultation_request"); setDone({ reference: json.data.reference, startsAt: json.data.startsAt ?? chosen }); return; }
      setErrors(json.error?.fields ?? {});
      setMessage(json.error?.message ?? "Something went wrong. Please try again.");
      if (res.status === 409) { setChosen(null); loadSlots(); }
    } catch {
      setMessage("We could not send your request. Check your connection and try again.");
    } finally { setBusy(false); }
  }

  if (config === null) return <p role="status" className="text-sm text-mist/70">Loading available times…</p>;
  if (!config.enabled) {
    return (
      <div role="status" className="rounded-2xl border border-dashed border-edge p-8 text-center">
        <h2 className="font-display text-xl font-semibold">Consultation booking is not open yet</h2>
        <p className="mt-2 text-sm text-mist/70">You can still tell us about your project and we will get back to you.</p>
        <Link href="/start-a-project" className="mt-4 inline-block text-sm text-signal hover:underline">Start a project</Link>
      </div>
    );
  }
  if (done) {
    return (
      <div role="status" className="rounded-2xl border border-signal bg-navy p-8">
        <h2 className="font-display text-2xl font-semibold">Consultation requested</h2>
        <p className="mt-3 text-mist/80">We are holding <strong>{fullIn(done.startsAt, tz)}</strong> ({tz}) for you. Your reference is <strong className="text-signal">{done.reference}</strong>. We will email you to confirm, with the meeting details.</p>
      </div>
    );
  }

  const err = (k: string) => errors[k] && <p id={`err-${k}`} role="alert" className="mt-1 text-xs text-danger">{errors[k]}</p>;
  const current = days.find((d) => d.key === day);
  return (
    <form onSubmit={submit} noValidate className="space-y-8">
      <div className="text-sm">
        <label htmlFor="tz">Your time zone</label>
        <select id="tz" className={field} value={tz} onChange={(e) => isValidTimeZone(e.target.value) && setTz(e.target.value)}>{zones.map((z) => <option key={z}>{z}</option>)}</select>
        <p className="mt-1 text-xs text-mist/60">Times are shown in your zone. Our hours are set in {config.businessTimezone}.{config.slotMinutes ? ` Each consultation is ${config.slotMinutes} minutes.` : ""}</p>
      </div>

      <fieldset>
        <legend className="font-display text-lg font-semibold">Choose a time</legend>
        {slots === null ? <p className="mt-3 text-sm text-mist/70">Loading…</p> : loadError ? (
          <p role="alert" className="mt-3 text-sm text-danger">We could not load the available times. <button type="button" onClick={loadSlots} className="underline">Try again</button></p>
        ) : days.length === 0 ? (
          <p role="status" className="mt-3 text-sm text-mist/70">There are no free times in the next two weeks. Please <Link href="/start-a-project" className="text-signal underline">send us a project inquiry</Link> and we will find a time.</p>
        ) : (
          <>
            <div role="tablist" aria-label="Days" className="mt-3 flex flex-wrap gap-2">
              {days.map((d) => <button key={d.key} type="button" role="tab" aria-selected={d.key === day} onClick={() => setDay(d.key)} className={`rounded-full border px-3 py-1.5 text-sm ${d.key === day ? "border-signal bg-navy text-white" : "border-edge text-mist/80 hover:border-volt"}`}>{d.label}</button>)}
            </div>
            <div role="radiogroup" aria-label={`Times on ${current?.label ?? ""}`} className="mt-4 grid grid-cols-3 gap-2 sm:grid-cols-5">
              {current?.slots.map((s) => <button key={s.iso} type="button" role="radio" aria-checked={chosen === s.iso} onClick={() => setChosen(s.iso)} className={`rounded-lg border px-2 py-2 text-sm ${chosen === s.iso ? "border-signal bg-navy text-white" : "border-edge text-mist/80 hover:border-volt"}`}>{s.time}</button>)}
            </div>
          </>
        )}
        {err("startsAt")}
      </fieldset>
      {message && <p role="alert" className="text-sm text-danger">{message}</p>}

      {chosen && (
        <div className="space-y-5">
          <p role="status" className="text-sm text-signal">Selected: {fullIn(chosen, tz)} ({tz})</p>
          <div className="grid gap-5 md:grid-cols-2">
            <div className="text-sm"><label htmlFor="c-name">Full name</label><input id="c-name" className={field} autoComplete="name" value={name} onChange={(e) => setName(e.target.value)} aria-invalid={!!errors.fullName} aria-describedby={errors.fullName ? "err-fullName" : undefined} />{err("fullName")}</div>
            <div className="text-sm"><label htmlFor="c-email">Email</label><input id="c-email" type="email" className={field} autoComplete="email" value={mail} onChange={(e) => setMail(e.target.value)} aria-invalid={!!errors.email} aria-describedby={errors.email ? "err-email" : undefined} />{err("email")}</div>
          </div>
          <div className="text-sm"><label htmlFor="c-topic">What would you like to discuss? (optional)</label><textarea id="c-topic" rows={3} maxLength={500} className={field} value={topic} onChange={(e) => setTopic(e.target.value)} />{err("topic")}</div>
          <div className="absolute -left-[9999px]" aria-hidden="true"><label>Website<input tabIndex={-1} autoComplete="off" value={website} onChange={(e) => setWebsite(e.target.value)} /></label></div>
          <label className="flex items-start gap-3 text-sm text-mist/80"><input type="checkbox" className="mt-1" checked={consent} onChange={(e) => setConsent(e.target.checked)} /><span>I agree that PriMus Solutions may use these details to arrange this consultation. See the <Link href="/privacy" className="underline">Privacy Policy</Link>.</span></label>
          {err("consent")}
          <button disabled={busy} className="rounded-full bg-signal px-6 py-3 text-sm font-medium text-ink hover:bg-white disabled:opacity-60">{busy ? "Sending" : "Request this time"}</button>
        </div>
      )}
    </form>
  );
}
