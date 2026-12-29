"use client";
import { defaultLeadOptions, type LeadOptions } from "@/lib/leadOptions";
import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { builderCategories, builderIntegrations, builderPlatforms } from "@/data/builder";
import { buildRequirements } from "@/lib/brief";
import { briefSchema } from "@/lib/briefSchema";
import { takeBriefPrefill } from "@/lib/briefPrefill";
import { site } from "@/config/site";

const steps = ["Project type", "Features", "Goals", "Integrations", "Delivery", "Review"] as const;
const field = "mt-1 w-full rounded-lg border border-edge bg-navy px-3 py-2.5 text-sm text-white placeholder:text-mist/70";

type State = {
  category: string; features: string[]; platforms: string[]; objectives: string; audience: string;
  integrations: string[]; timeline: string; budgetRange: string; extra: string;
  fullName: string; email: string; organization: string; country: string;
  contactMethod: "email" | "phone" | "whatsapp"; consent: boolean; website: string;
};

const initial: State = {
  category: "", features: [], platforms: [], objectives: "", audience: "", integrations: [], timeline: "", budgetRange: "", extra: "",
  fullName: "", email: "", organization: "", country: "", contactMethod: "email", consent: false, website: "",
};

function toggle(list: string[], v: string) {
  return list.includes(v) ? list.filter((x) => x !== v) : [...list, v];
}

export function ProjectBuilder({ options = defaultLeadOptions }: { options?: LeadOptions }) {
  const [step, setStep] = useState(0);
  const [s, setS] = useState<State>(initial);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const [serverError, setServerError] = useState<string | null>(null);
  const [reference, setReference] = useState<{ ref: string; consultation: boolean } | null>(null);
  const [fromAssistant, setFromAssistant] = useState(false);
  const heading = useRef<HTMLHeadingElement>(null);
  const set = <K extends keyof State>(k: K, v: State[K]) => setS((p) => ({ ...p, [k]: v }));

  useEffect(() => { heading.current?.focus(); }, [step]);
  useEffect(() => {
    const p = takeBriefPrefill(options);
    if (p) { setS((prev) => ({ ...prev, ...p })); setFromAssistant(true); }
  }, []);

  const category = builderCategories.find((c) => c.id === s.category);
  const preview = buildRequirements({ ...s, requestConsultation: false });

  function validateStep(): boolean {
    const e: Record<string, string> = {};
    if (step === 0 && !s.category) e.category = "Choose the closest project type.";
    if (step === 2) {
      if (s.objectives.trim().length < 10) e.objectives = "Describe your objectives in at least 10 characters.";
      if (s.audience.trim().length < 3) e.audience = "Tell us who this is for.";
    }
    setErrors(e);
    return Object.keys(e).length === 0;
  }

  const next = () => { if (validateStep()) setStep((n) => Math.min(n + 1, steps.length - 1)); };
  const back = () => { setErrors({}); setStep((n) => Math.max(n - 1, 0)); };

  async function submit(requestConsultation: boolean) {
    setServerError(null);
    const payload = { ...s, requestConsultation, ...(fromAssistant ? { fromAssistant: true } : {}) };
    const check = briefSchema.safeParse(payload);
    if (!check.success) {
      const e: Record<string, string> = {};
      for (const i of check.error.issues) e[String(i.path[0])] = i.message;
      setErrors(e);
      return;
    }
    setErrors({});
    setBusy(true);
    try {
      const res = await fetch("/api/briefs", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(check.data) });
      const json = await res.json();
      if (res.ok) return setReference({ ref: json.data.reference, consultation: requestConsultation });
      if (json.error?.fields) setErrors(json.error.fields);
      setServerError(json.error?.message ?? "Something went wrong. Please try again.");
    } catch {
      setServerError("We could not send your brief. Check your connection and try again.");
    } finally {
      setBusy(false);
    }
  }

  if (reference) {
    return (
      <div role="status" className="rounded-2xl border border-signal bg-navy p-8">
        <h2 className="font-display text-2xl font-semibold">{reference.consultation ? "Consultation requested" : "Brief submitted"}</h2>
        <p className="mt-3 text-mist/80">Your reference is <strong className="text-signal">{reference.ref}</strong>. Our team will review your brief and reply by your preferred contact method. Nothing here is a quote until we confirm scope with you.</p>
        <Link href="/" className="mt-6 inline-block text-signal hover:underline">Back to home</Link>
      </div>
    );
  }

  const err = (k: string) => errors[k] && <p id={`err-${k}`} role="alert" className="mt-1 text-xs text-danger">{errors[k]}</p>;
  const aria = (k: string) => ({ "aria-invalid": !!errors[k], "aria-describedby": errors[k] ? `err-${k}` : undefined });
  const check = (label: string, list: string[], key: "features" | "platforms" | "integrations") => (
    <label key={label} className="flex items-start gap-3 rounded-lg border border-edge px-3 py-2 text-sm hover:border-volt">
      <input type="checkbox" className="mt-0.5" checked={list.includes(label)} onChange={() => set(key, toggle(list, label))} />
      <span>{label}</span>
    </label>
  );

  return (
    <div>
      <ol aria-label="Progress" className="mb-8 flex flex-wrap gap-2 text-xs">
        {steps.map((t, i) => (
          <li key={t} aria-current={i === step ? "step" : undefined}
            className={`rounded-full border px-3 py-1 ${i === step ? "border-signal text-white" : i < step ? "border-edge text-mist/90" : "border-edge text-mist/70"}`}>
            {i + 1}. {t}
          </li>
        ))}
      </ol>

      {fromAssistant && <p role="note" className="mb-4 rounded-lg border border-signal/50 p-3 text-sm text-mist/85">This brief was prepared from your chat by our AI assistant using only what you wrote. It is preliminary, so please check every step and change anything that is wrong before you send it.</p>}
      <h2 ref={heading} tabIndex={-1} className="font-display text-2xl font-semibold outline-none">
        {["What are you building?", "What should it do?", "What is it for?", "What does it connect to?", "How do you want to deliver it?", "Review your brief"][step]}
      </h2>

      <div className="mt-6 space-y-5">
        {step === 0 && (
          <fieldset>
            <legend className="sr-only">Project type</legend>
            <div role="radiogroup" className="grid gap-3 sm:grid-cols-2">
              {builderCategories.map((c) => (
                <button key={c.id} type="button" role="radio" aria-checked={s.category === c.id}
                  onClick={() => setS((p) => (p.category === c.id ? p : { ...p, category: c.id, features: [] }))}
                  className={`rounded-xl border p-4 text-left transition ${s.category === c.id ? "border-signal bg-navy" : "border-edge hover:border-volt"}`}>
                  <span className="block font-medium">{c.label}</span>
                  <span className="text-sm text-mist/70">{c.description}</span>
                </button>
              ))}
            </div>
            {err("category")}
          </fieldset>
        )}

        {step === 1 && category && (
          <>
            <fieldset>
              <legend className="mb-2 text-sm text-mist/70">Features for: {category.label}. Pick any that apply.</legend>
              <div className="grid gap-2 sm:grid-cols-2">{category.features.map((f) => check(f, s.features, "features"))}</div>
            </fieldset>
            <fieldset>
              <legend className="mb-2 text-sm text-mist/70">Platforms</legend>
              <div className="grid gap-2 sm:grid-cols-3">{builderPlatforms.map((p) => check(p, s.platforms, "platforms"))}</div>
            </fieldset>
          </>
        )}

        {step === 2 && (
          <>
            <div>
              <label htmlFor="b-objectives" className="block text-sm">What do you want to achieve?</label>
              <textarea id="b-objectives" rows={4} className={field} value={s.objectives} onChange={(e) => set("objectives", e.target.value)} {...aria("objectives")} />{err("objectives")}
            </div>
            <div>
              <label htmlFor="b-audience" className="block text-sm">Who will use it?</label>
              <input id="b-audience" className={field} value={s.audience} onChange={(e) => set("audience", e.target.value)} placeholder="For example: clinic receptionists and patients" {...aria("audience")} />{err("audience")}
            </div>
          </>
        )}

        {step === 3 && (
          <fieldset>
            <legend className="mb-2 text-sm text-mist/70">Select anything you expect to connect with.</legend>
            <div className="grid gap-2 sm:grid-cols-2">{builderIntegrations.map((i) => check(i, s.integrations, "integrations"))}</div>
          </fieldset>
        )}

        {step === 4 && (
          <>
            <div className="grid gap-5 sm:grid-cols-2">
              <label className="text-sm">Preferred timeline
                <select className={field} value={s.timeline} onChange={(e) => set("timeline", e.target.value)}><option value="">Choose a timeline</option>{options.timelines.map((t) => <option key={t}>{t}</option>)}</select>
              </label>
              <label className="text-sm">Budget range
                <select className={field} value={s.budgetRange} onChange={(e) => set("budgetRange", e.target.value)}><option value="">Choose a range</option>{options.budgetRanges.map((b) => <option key={b}>{b}</option>)}</select>
              </label>
            </div>
            <label className="block text-sm">Anything else we should know? (optional)
              <textarea rows={3} className={field} value={s.extra} onChange={(e) => set("extra", e.target.value)} />
            </label>
            <p className="text-xs text-mist/60">Budget and timeline are your preferences. Our team confirms what is realistic.</p>
          </>
        )}

        {step === 5 && (
          <>
            <section aria-label="Generated requirements" className="rounded-2xl border border-edge bg-navy/60 p-5">
              <p className="mb-2 text-xs text-signal">Preliminary summary generated from your answers. Not a quote.</p>
              <pre className="max-h-72 overflow-auto whitespace-pre-wrap text-sm text-mist/85">{preview}</pre>
            </section>
            <div className="grid gap-5 sm:grid-cols-2">
              <div className="text-sm"><label htmlFor="b-name">Full name</label><input id="b-name" className={field} autoComplete="name" value={s.fullName} onChange={(e) => set("fullName", e.target.value)} {...aria("fullName")} />{err("fullName")}</div>
              <div className="text-sm"><label htmlFor="b-email">Business email</label><input id="b-email" className={field} type="email" autoComplete="email" value={s.email} onChange={(e) => set("email", e.target.value)} {...aria("email")} />{err("email")}</div>
              <label className="text-sm">Company or organization<input className={field} autoComplete="organization" value={s.organization} onChange={(e) => set("organization", e.target.value)} /></label>
              <label className="text-sm">Country<input className={field} autoComplete="country-name" value={s.country} onChange={(e) => set("country", e.target.value)} /></label>
              <label className="text-sm">Preferred contact
                <select className={field} value={s.contactMethod} onChange={(e) => set("contactMethod", e.target.value as State["contactMethod"])}>
                  <option value="email">Email</option><option value="phone">Phone call</option><option value="whatsapp">WhatsApp</option>
                </select>
              </label>
            </div>
            <div className="absolute -left-[9999px]" aria-hidden="true"><label>Website<input tabIndex={-1} autoComplete="off" value={s.website} onChange={(e) => set("website", e.target.value)} /></label></div>
            <label className="flex items-start gap-3 text-sm text-mist/80">
              <input type="checkbox" className="mt-1" checked={s.consent} onChange={(e) => set("consent", e.target.checked)} />
              <span>I agree that PriMus Solutions may use these details to respond. See the <Link className="underline" href="/privacy">Privacy Policy</Link>.</span>
            </label>
            {err("consent")}
            {serverError && <p role="alert" className="text-sm text-danger">{serverError}</p>}
          </>
        )}
      </div>

      <div className="mt-8 flex flex-wrap gap-3">
        {step > 0 && <button type="button" onClick={back} className="rounded-full border border-edge px-5 py-2.5 text-sm hover:border-signal">Back</button>}
        {step < steps.length - 1 ? (
          <button type="button" onClick={next} className="rounded-full bg-signal px-6 py-2.5 text-sm font-medium text-ink hover:bg-white">Continue</button>
        ) : (
          <>
            <button type="button" disabled={busy} onClick={() => submit(false)} className="rounded-full bg-signal px-6 py-2.5 text-sm font-medium text-ink hover:bg-white disabled:opacity-60">{busy ? "Sending" : "Submit brief"}</button>
            <button type="button" disabled={busy} onClick={() => submit(true)} className="rounded-full border border-signal px-6 py-2.5 text-sm hover:bg-navy disabled:opacity-60">Request a consultation</button>
          </>
        )}
      </div>
    </div>
  );
}
