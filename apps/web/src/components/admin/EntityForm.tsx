"use client";
import { useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { entities, toPayload, type EntityKey, type Field } from "@/lib/admin/entities";
import { appendLine, insertAtCaret, mediaLine, mediaMarkdown, type MediaItem } from "@/lib/admin/media";
import { MediaPicker } from "./MediaPicker";
import { inputCls } from "./ui";

export function EntityForm({ entityKey, id, initial }: { entityKey: EntityKey; id?: string; initial: Record<string, string> }) {
  const entity = entities[entityKey];
  const router = useRouter();
  const [values, setValues] = useState<Record<string, string>>(initial);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [message, setMessage] = useState<{ kind: "error" | "ok"; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true); setMessage(null); setErrors({});
    try {
      const res = await fetch(`/api/admin/${entityKey}${id ? `/${id}` : ""}`, {
        method: id ? "PUT" : "POST",
        headers: { "Content-Type": "application/json", "X-Requested-With": "pm-admin" },
        body: JSON.stringify(toPayload(entity, values)),
      });
      if (res.status === 401) { window.location.href = "/admin/login?expired=1"; return; }
      const json = await res.json().catch(() => ({}));
      if (res.ok) {
        if (!id) { router.push(`/admin/${entityKey}/${json.data.id}?saved=1`); return; }
        setMessage({ kind: "ok", text: "Saved. Published changes appear on the public site within seconds." });
        router.refresh();
      } else {
        setErrors(json.error?.fields ?? {});
        setMessage({ kind: "error", text: json.error?.message ?? "Something went wrong. Please try again." });
      }
    } catch {
      setMessage({ kind: "error", text: "We could not reach the server. Check your connection and try again." });
    } finally {
      setBusy(false);
    }
  }

  // The picture library button: add a line, put Markdown where the cursor is, or fill in one address.
  const fields = useRef<Record<string, HTMLInputElement | HTMLTextAreaElement | null>>({});
  function pick(f: Field, m: MediaItem) {
    const el = fields.current[f.name];
    const current = values[f.name] ?? "";
    if (f.library === "markdown") {
      const { text, caret } = insertAtCaret(current, el?.selectionStart ?? current.length, mediaMarkdown(m));
      setValues((p) => ({ ...p, [f.name]: text }));
      setTimeout(() => { el?.focus(); el?.setSelectionRange(caret, caret); }, 0);
    } else if (f.library === "images") {
      setValues((p) => ({ ...p, [f.name]: appendLine(current, mediaLine(m)) }));
    } else {
      setValues((p) => ({ ...p, [f.name]: m.url }));
    }
  }

  return (
    <form onSubmit={submit} noValidate className="space-y-5">
      {entity.fields.map((f) => {
        const fid = `f-${f.name}`;
        const describedBy = [f.help ? `${fid}-help` : "", errors[f.name] ? `${fid}-err` : ""].filter(Boolean).join(" ") || undefined;
        const common = { id: fid, name: f.name, "aria-invalid": !!errors[f.name], "aria-describedby": describedBy, className: inputCls, ref: (el: HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement | null) => { fields.current[f.name] = el as HTMLInputElement | HTMLTextAreaElement | null; } };
        const set = (v: string) => setValues((p) => ({ ...p, [f.name]: v }));
        if (f.type === "checkbox") {
          return (
            <div key={f.name} className="text-sm">
              <div className="flex items-center gap-2">
                <input id={fid} name={f.name} type="checkbox" aria-describedby={describedBy} checked={values[f.name] === "true"} onChange={(e) => set(e.target.checked ? "true" : "false")} className="h-4 w-4" />
                <label htmlFor={fid}>{f.label}</label>
              </div>
              {f.help && <p id={`${fid}-help`} className="mt-1 text-xs text-mist/60">{f.help}</p>}
            </div>
          );
        }
        return (
          <div key={f.name} className="text-sm">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <label htmlFor={fid}>{f.label}{f.required && <span className="text-signal"> *</span>}</label>
              {f.library && <MediaPicker onPick={(m) => pick(f, m)} />}
            </div>
            {f.type === "select" ? (
              <select {...common} value={values[f.name] ?? ""} onChange={(e) => set(e.target.value)}>{f.options!.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}</select>
            ) : f.type === "textarea" || f.type === "lines" || f.type === "images" ? (
              <textarea {...common} rows={f.rows ?? 4} value={values[f.name] ?? ""} onChange={(e) => set(e.target.value)} />
            ) : (
              <input {...common} type={f.type === "datetime" ? "datetime-local" : f.type === "number" ? "number" : "text"} value={values[f.name] ?? ""} onChange={(e) => set(e.target.value)} />
            )}
            {f.help && <p id={`${fid}-help`} className="mt-1 text-xs text-mist/60">{f.help}</p>}
            {errors[f.name] && <p id={`${fid}-err`} role="alert" className="mt-1 text-xs text-danger">{errors[f.name]}</p>}
          </div>
        );
      })}
      {message && <p role={message.kind === "error" ? "alert" : "status"} className={`text-sm ${message.kind === "error" ? "text-danger" : "text-success"}`}>{message.text}</p>}
      <button disabled={busy} className="rounded-full bg-signal px-6 py-2.5 text-sm font-medium text-ink hover:bg-white disabled:opacity-60">{busy ? "Saving" : id ? "Save changes" : `Create ${entity.singular}`}</button>
    </form>
  );
}
