"use client";
import { useState } from "react";

type Option = { slug: string; title: string; sessions: { id: string; label: string }[] };
const field = "mt-1 w-full rounded-lg border border-edge bg-navy px-3 py-2 text-sm text-white";

export function TrainingForm({ courses }: { courses: Option[] }) {
  const [slug, setSlug] = useState("");
  const [busy, setBusy] = useState(false);
  const [errors, setErrors] = useState<string[]>([]);
  const [reference, setReference] = useState("");
  const sessions = courses.find((c) => c.slug === slug)?.sessions ?? [];

  async function submit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const v = Object.fromEntries(new FormData(e.currentTarget)) as Record<string, string>;
    setBusy(true); setErrors([]);
    try {
      const res = await fetch("/api/training", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ ...v, seats: Number(v.seats), consent: v.consent === "on" }) });
      const json = await res.json();
      if (res.ok) setReference(json.data.reference);
      else setErrors(json.error.fields ? Object.values(json.error.fields) : [json.error.message]);
    } catch { setErrors(["We could not send your request. Please try again."]); } finally { setBusy(false); }
  }

  if (reference) return <p role="status" className="mt-6">Request received. Your reference is <strong>{reference}</strong>. We will contact you to confirm. Keep the reference if you want to <a className="underline" href="/pay">pay online</a>.</p>;
  return (
    <form onSubmit={submit} className="mt-6 max-w-xl space-y-3 text-sm">
      <label className="block">Course<select name="courseSlug" value={slug} onChange={(e) => setSlug(e.target.value)} className={field}>
        <option value="">Corporate or custom training</option>
        {courses.map((c) => <option key={c.slug} value={c.slug}>{c.title}</option>)}
      </select></label>
      {sessions.length > 0 && <label className="block">Date<select name="sessionId" className={field}>
        <option value="">Not sure yet</option>
        {sessions.map((s) => <option key={s.id} value={s.id}>{s.label}</option>)}
      </select></label>}
      <label className="block">Full name<input name="fullName" required autoComplete="name" className={field} /></label>
      <label className="block">Email<input name="email" type="email" required autoComplete="email" className={field} /></label>
      <label className="block">Organisation (optional)<input name="organisation" autoComplete="organization" className={field} /></label>
      <label className="block">Number of places<input name="seats" type="number" min={1} max={500} defaultValue={1} required className={field} /></label>
      <label className="block">What do you want to learn? (optional)<textarea name="message" rows={3} maxLength={2000} className={field} /></label>
      <input name="website" tabIndex={-1} autoComplete="off" aria-hidden="true" className="absolute -left-[9999px]" />
      <label className="flex gap-2"><input type="checkbox" name="consent" required />I agree to be contacted about this request.</label>
      {errors.length > 0 && <ul role="alert" className="text-danger">{errors.map((m) => <li key={m}>{m}</li>)}</ul>}
      <button disabled={busy} className="rounded-full bg-signal px-6 py-3 font-medium text-ink hover:bg-white disabled:opacity-60">Send request</button>
    </form>
  );
}
