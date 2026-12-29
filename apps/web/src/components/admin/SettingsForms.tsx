"use client";
import { useState } from "react";
import Link from "next/link";
import { choicesText, fieldErrors, parseChoices, parseRecipients, recipientsText, savedNote, sourceNote, type CompanyDetails, type LeadOptionSettings, type NotificationSettings } from "@/lib/admin/settings";
import { inputCls } from "./ui";

type Msg = { ok: boolean; text: string } | null;

async function put(path: string, body: unknown) {
  const res = await fetch(path, { method: "PUT", headers: { "Content-Type": "application/json", "X-Requested-With": "pm-admin" }, body: JSON.stringify(body) });
  if (res.status === 401) { window.location.href = "/admin/login?expired=1"; return null; }
  return { ok: res.ok, status: res.status, json: await res.json().catch(() => ({})) };
}

function Status({ msg }: { msg: Msg }) {
  return <p role={msg && !msg.ok ? "alert" : "status"} className={`text-sm ${msg ? (msg.ok ? "text-success" : "text-danger") : ""}`}>{msg?.text}</p>;
}

export function CompanyForm({ initial }: { initial: CompanyDetails }) {
  const [f, setF] = useState<CompanyDetails>(initial);
  const [errs, setErrs] = useState<Record<string, string>>({});
  const [msg, setMsg] = useState<Msg>(null);
  const [busy, setBusy] = useState(false);
  const top = (k: "email" | "phone" | "address", v: string) => setF((p) => ({ ...p, [k]: v }));
  const soc = (k: keyof CompanyDetails["social"], v: string) => setF((p) => ({ ...p, social: { ...p.social, [k]: v } }));

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setMsg(null); setErrs({}); setBusy(true);
    try {
      const r = await put("/api/admin/settings/company", f);
      if (!r) return;
      if (r.ok) { setMsg({ ok: true, text: "Saved. The website shows these details within moments." }); return; }
      setErrs(fieldErrors(r.json));
      setMsg({ ok: false, text: r.status === 422 ? "Some details need fixing. See the messages below." : (r.json.error?.message ?? "Could not save.") });
    } catch { setMsg({ ok: false, text: "Could not reach the server." }); } finally { setBusy(false); }
  }

  const field = (id: string, label: string, key: string, value: string, onChange: (v: string) => void, help: string, opts: { type?: string; multiline?: boolean } = {}) => (
    <div className="text-sm">
      <label htmlFor={id}>{label}</label>
      {opts.multiline
        ? <textarea id={id} rows={4} maxLength={300} className={inputCls} value={value} onChange={(e) => onChange(e.target.value)} aria-describedby={`${id}-h`} aria-invalid={!!errs[key]} />
        : <input id={id} type={opts.type ?? "text"} className={inputCls} value={value} onChange={(e) => onChange(e.target.value)} aria-describedby={`${id}-h`} aria-invalid={!!errs[key]} />}
      <p id={`${id}-h`} className="mt-1 text-xs text-mist/60">{help}</p>
      {errs[key] && <p className="mt-1 text-xs text-danger" role="alert">{errs[key]}</p>}
    </div>
  );

  return (
    <form onSubmit={save} className="space-y-5" noValidate>
      {field("co-email", "Contact email", "email", f.email, (v) => top("email", v), "Shown in the footer, on the contact page and in the Privacy Policy and Terms. Leave empty to use the address set at deployment.", { type: "email" })}
      {field("co-phone", "Phone", "phone", f.phone, (v) => top("phone", v), "For example +254 700 000000. Leave empty to show none.")}
      {field("co-address", "Office address", "address", f.address, (v) => top("address", v), "Only fill this in if you want a public address. Up to 4 lines. Leave empty to show none.", { multiline: true })}
      <fieldset className="space-y-5 rounded-xl border border-edge p-4">
        <legend className="px-2 text-sm font-medium">Social profiles</legend>
        {field("co-linkedin", "LinkedIn", "social.linkedin", f.social.linkedin, (v) => soc("linkedin", v), "The full https:// address of your LinkedIn page.", { type: "url" })}
        {field("co-github", "GitHub", "social.github", f.social.github, (v) => soc("github", v), "The full https:// address of your GitHub page.", { type: "url" })}
        {field("co-x", "X (Twitter)", "social.x", f.social.x, (v) => soc("x", v), "The full https:// address of your X profile.", { type: "url" })}
      </fieldset>
      <div className="flex items-center gap-4">
        <button disabled={busy} className="rounded-full bg-signal px-6 py-2 text-sm font-medium text-ink hover:bg-white disabled:opacity-60">{busy ? "Saving…" : "Save company details"}</button>
        <Status msg={msg} />
      </div>
    </form>
  );
}

export function NotificationsForm({ initial }: { initial: NotificationSettings }) {
  const [text, setText] = useState(recipientsText(initial.recipients));
  const [note, setNote] = useState(sourceNote(initial));
  const [err, setErr] = useState("");
  const [msg, setMsg] = useState<Msg>(null);
  const [busy, setBusy] = useState(false);

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setMsg(null); setErr(""); setBusy(true);
    try {
      const r = await put("/api/admin/settings/notifications", { recipients: parseRecipients(text) });
      if (!r) return;
      if (r.ok) {
        const saved = r.json.data as NotificationSettings;
        setText(recipientsText(saved.recipients)); setNote(sourceNote(saved));
        setMsg({ ok: true, text: "Saved." });
        return;
      }
      setErr(fieldErrors(r.json).recipients ?? "");
      setMsg({ ok: false, text: r.status === 422 ? "That list could not be saved." : (r.json.error?.message ?? "Could not save.") });
    } catch { setMsg({ ok: false, text: "Could not reach the server." }); } finally { setBusy(false); }
  }

  return (
    <form onSubmit={save} className="space-y-4" noValidate>
      <div className="text-sm">
        <label htmlFor="notify-list">Who receives internal notifications</label>
        <textarea id="notify-list" rows={4} className={inputCls} value={text} onChange={(e) => setText(e.target.value)} aria-describedby="notify-h" aria-invalid={!!err} placeholder="team@example.com" />
        <p id="notify-h" className="mt-1 text-xs text-mist/60">One address per line, up to 5. Each person gets their own copy of every new inquiry and consultation request. Leave empty to use the address set when the site was deployed.</p>
        {err && <p className="mt-1 text-xs text-danger" role="alert">{err}</p>}
        <p className="mt-2 text-xs text-mist/75">{note}</p>
      </div>
      <div className="flex items-center gap-4">
        <button disabled={busy} className="rounded-full bg-signal px-6 py-2 text-sm font-medium text-ink hover:bg-white disabled:opacity-60">{busy ? "Saving…" : "Save recipients"}</button>
        <Status msg={msg} />
      </div>
    </form>
  );
}

export function LeadOptionsForm({ initial }: { initial: LeadOptionSettings }) {
  const [budget, setBudget] = useState(choicesText(initial.budgetRanges));
  const [timelines, setTimelines] = useState(choicesText(initial.timelines));
  const [errs, setErrs] = useState<Record<string, string>>({});
  const [msg, setMsg] = useState<Msg>(null);
  const [busy, setBusy] = useState(false);

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setMsg(null); setErrs({}); setBusy(true);
    try {
      const r = await put("/api/admin/settings/lead-options", { budgetRanges: parseChoices(budget), timelines: parseChoices(timelines) });
      if (!r) return;
      if (r.ok) {
        const saved = r.json.data as LeadOptionSettings;
        setBudget(choicesText(saved.budgetRanges)); setTimelines(choicesText(saved.timelines));
        setMsg({ ok: true, text: savedNote(saved) });
        return;
      }
      setErrs(fieldErrors(r.json));
      setMsg({ ok: false, text: r.status === 422 ? (r.json.error?.message ?? "Some of the choices need fixing.") : (r.json.error?.message ?? "Could not save.") });
    } catch { setMsg({ ok: false, text: "Could not reach the server." }); } finally { setBusy(false); }
  }

  const box = (id: string, label: string, key: "budgetRanges" | "timelines", value: string, set: (v: string) => void, help: string) => (
    <div className="text-sm">
      <label htmlFor={id}>{label}</label>
      <textarea id={id} rows={6} className={inputCls} value={value} onChange={(e) => set(e.target.value)} aria-describedby={`${id}-h`} aria-invalid={!!errs[key]} />
      <p id={`${id}-h`} className="mt-1 text-xs text-mist/60">{help}</p>
      {errs[key] && <p className="mt-1 text-xs text-danger" role="alert">{errs[key]}</p>}
    </div>
  );

  return (
    <form onSubmit={save} className="space-y-5" noValidate>
      {box("lo-budget", "Budget ranges", "budgetRanges", budget, setBudget, "One choice per line, in the order visitors should see them. Up to 20, each up to 60 characters. Use your own currency if you like.")}
      {box("lo-timelines", "Timelines", "timelines", timelines, setTimelines, "One choice per line, in the order to show them.")}
      <p className="text-xs text-mist/75">These are guidance for your team, never a quote. Each choice scores points for lead priority: a choice you keep keeps its points, a new one starts at 0 (set it under <Link className="underline" href="/admin/scoring">Lead scoring</Link>), and every existing lead is rescored when you save. What visitors already chose is never changed.</p>
      <div className="flex flex-wrap items-center gap-4">
        <button disabled={busy} className="rounded-full bg-signal px-6 py-2 text-sm font-medium text-ink hover:bg-white disabled:opacity-60">{busy ? "Saving…" : "Save choices"}</button>
        <button type="button" onClick={() => { setBudget(choicesText(initial.defaults.budgetRanges)); setTimelines(choicesText(initial.defaults.timelines)); setMsg(null); setErrs({}); }} className="text-sm underline underline-offset-2">Fill in the original choices</button>
        <Status msg={msg} />
      </div>
    </form>
  );
}
