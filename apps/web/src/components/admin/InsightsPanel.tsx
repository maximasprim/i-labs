"use client";
import Link from "next/link";
import { useState } from "react";
import { inputCls } from "./ui";

type Insights = {
  summary: string; services: { slug: string; title: string; reason: string }[]; missing: string[]; followUp: string; mode: "ai" | "fallback"; disclosure: string;
};
const failures: Record<number, string> = {
  503: "The AI assistant is not connected, so drafts are not available.",
  502: "The AI service could not prepare a draft right now. Try again in a moment.",
  404: "This lead could not be found.",
};

export function InsightsPanel({ leadId }: { leadId: string }) {
  const [data, setData] = useState<Insights | null>(null);
  const [draft, setDraft] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);

  async function generate() {
    setBusy(true); setError(null); setCopied(false);
    try {
      const res = await fetch(`/api/admin/leads/${leadId}/insights`, { method: "POST", headers: { "Content-Type": "application/json", "X-Requested-With": "pm-admin" }, body: "{}" });
      if (res.status === 401) { window.location.href = "/admin/login?expired=1"; return; }
      const json = await res.json().catch(() => ({}));
      if (!res.ok) { setError(failures[res.status] ?? json.error?.message ?? "Something went wrong."); return; }
      setData(json.data); setDraft(json.data.followUp);
    } catch {
      setError("Could not reach the server.");
    } finally {
      setBusy(false);
    }
  }

  async function copy() {
    try { await navigator.clipboard.writeText(draft); setCopied(true); } catch { setError("Copying is blocked in this browser. Select the text and copy it."); }
  }

  return (
    <section aria-labelledby="ai-title">
      <h2 id="ai-title" className="font-display text-xl font-semibold">AI draft</h2>
      <p className="mt-2 text-xs text-mist/60">Prepares a summary, suggested services and a follow-up draft. Only the project request is sent to the AI provider. The name, email and organization are never sent, and contact details typed into the message are removed first.</p>
      <button type="button" onClick={generate} disabled={busy} className="mt-3 rounded-full border border-signal px-4 py-1.5 text-sm hover:bg-navy disabled:opacity-60">{busy ? "Preparing…" : data ? "Prepare again" : "Prepare summary and draft follow-up"}</button>
      {error && <p role="alert" className="mt-3 text-xs text-danger">{error}</p>}
      {data && (
        <div className="mt-4 space-y-4 text-sm">
          <p role="note" className="rounded-lg border border-warn/40 p-3 text-xs text-mist/85">
            {data.mode === "ai" ? data.disclosure : "The AI was not available, so this is a simple template. "}
            You decide what to send. Nothing here is sent automatically.
          </p>
          <div><h3 className="text-xs uppercase tracking-wide text-mist/60">Summary</h3><p className="mt-1 whitespace-pre-wrap break-words text-mist/90">{data.summary}</p></div>
          {data.services.length > 0 && (
            <div><h3 className="text-xs uppercase tracking-wide text-mist/60">Services that may fit</h3>
              <ul className="mt-1 space-y-1">{data.services.map((s) => <li key={s.slug}><Link href={`/services/${s.slug}`} target="_blank" className="text-signal hover:underline">{s.title}</Link>{s.reason && <span className="text-mist/70"> — {s.reason}</span>}</li>)}</ul></div>
          )}
          {data.missing.length > 0 && (
            <div><h3 className="text-xs uppercase tracking-wide text-mist/60">Worth asking</h3><ul className="mt-1 list-disc space-y-1 pl-5 text-mist/85">{data.missing.map((m) => <li key={m}>{m}</li>)}</ul></div>
          )}
          <div>
            <label htmlFor="ai-draft" className="text-xs uppercase tracking-wide text-mist/60">Follow-up draft (edit before using)</label>
            <textarea id="ai-draft" rows={9} className={inputCls} value={draft} onChange={(e) => setDraft(e.target.value)} />
            <div className="mt-2 flex items-center gap-3">
              <button type="button" onClick={copy} className="rounded-full bg-signal px-4 py-1.5 text-sm font-medium text-ink hover:bg-white">Copy draft</button>
              {copied && <span role="status" className="text-xs text-success">Copied. Replace [Name] and [Your name] before sending.</span>}
            </div>
          </div>
        </div>
      )}
    </section>
  );
}
