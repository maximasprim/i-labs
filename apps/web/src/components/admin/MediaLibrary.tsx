"use client";
import { useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { formatBytes } from "@/lib/uploads";
import { formatDateTime } from "@/lib/admin/format";
import { checkPicture, mediaLine, mediaMarkdown, type MediaItem } from "@/lib/admin/media";
import { inputCls } from "@/components/admin/ui";

const headers = { "X-Requested-With": "pm-admin" };

/**
 * The picture library: add a picture (with the description every picture needs), see what is there, change a description, copy
 * what to paste into a page, and erase a picture that nothing shows any more. Whether a person may do these is decided by the API.
 */
export function MediaLibrary({ items, maxBytes }: { items: MediaItem[]; maxBytes: number }) {
  const router = useRouter();
  const fileRef = useRef<HTMLInputElement>(null);
  const [alt, setAlt] = useState("");
  const [file, setFile] = useState<File | null>(null);
  const [errors, setErrors] = useState<{ file?: string; alt?: string; form?: string }>({});
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState("");
  const [editing, setEditing] = useState<{ id: string; alt: string } | null>(null);
  const [confirming, setConfirming] = useState<string | null>(null);
  const [rowError, setRowError] = useState<{ id: string; text: string } | null>(null);
  const [fallback, setFallback] = useState<string | null>(null);

  function choose(f: File | null) {
    setFile(f);
    setErrors((e) => ({ ...e, file: f ? checkPicture(f, maxBytes) ?? undefined : undefined, form: undefined }));
  }

  async function add(e: React.FormEvent) {
    e.preventDefault();
    const next: typeof errors = {};
    if (!file) next.file = "Choose a picture.";
    else { const p = checkPicture(file, maxBytes); if (p) next.file = p; }
    const a = alt.trim();
    if (a.length < 3 || a.length > 200) next.alt = "Describe the picture in 3 to 200 characters, for people who cannot see it.";
    setErrors(next);
    if (next.file || next.alt || !file) return;
    setBusy(true); setNote("");
    try {
      const form = new FormData();
      form.append("alt", a);
      form.append("file", file, file.name);
      const res = await fetch("/api/admin/media", { method: "POST", headers, body: form });
      if (res.status === 401) { window.location.href = "/admin/login?expired=1"; return; }
      const json = await res.json().catch(() => ({}));
      if (res.ok) {
        setAlt(""); setFile(null); if (fileRef.current) fileRef.current.value = "";
        setNote(`${json.data?.name ?? "The picture"} was added.`);
        router.refresh();
      } else {
        setErrors({ file: json.error?.fields?.file, alt: json.error?.fields?.alt, form: json.error?.fields?.file || json.error?.fields?.alt ? undefined : json.error?.message ?? "The picture could not be added." });
      }
    } catch {
      setErrors({ form: "Could not reach the server. Check your connection and try again." });
    } finally {
      setBusy(false);
    }
  }

  async function saveAlt(m: MediaItem) {
    if (!editing) return;
    setBusy(true); setRowError(null);
    try {
      const res = await fetch(`/api/admin/media/${m.id}`, { method: "PATCH", headers: { ...headers, "Content-Type": "application/json" }, body: JSON.stringify({ alt: editing.alt.trim() }) });
      if (res.status === 401) { window.location.href = "/admin/login?expired=1"; return; }
      const json = await res.json().catch(() => ({}));
      if (res.ok) { setEditing(null); router.refresh(); }
      else setRowError({ id: m.id, text: json.error?.fields?.alt ?? json.error?.message ?? "The description could not be saved." });
    } catch {
      setRowError({ id: m.id, text: "Could not reach the server." });
    } finally {
      setBusy(false);
    }
  }

  async function erase(m: MediaItem) {
    setBusy(true); setRowError(null);
    try {
      const res = await fetch(`/api/admin/media/${m.id}/erase`, { method: "POST", headers: { ...headers, "Content-Type": "application/json" }, body: "{}" });
      if (res.status === 401) { window.location.href = "/admin/login?expired=1"; return; }
      const json = await res.json().catch(() => ({}));
      if (res.ok) { setConfirming(null); setNote(`${m.name} was erased.`); router.refresh(); }
      else setRowError({ id: m.id, text: json.error?.message ?? "The picture could not be erased." });
    } catch {
      setRowError({ id: m.id, text: "Could not reach the server." });
    } finally {
      setBusy(false);
    }
  }

  async function copy(text: string, what: string) {
    setFallback(null);
    try {
      await navigator.clipboard.writeText(text);
      setNote(`Copied ${what}.`);
    } catch {
      setNote("");
      setFallback(text); // the browser refused: show the text so it can be copied by hand
    }
  }

  return (
    <div>
      <form onSubmit={add} noValidate aria-label="Add a picture" className="rounded-2xl border border-edge p-5">
        <h2 className="font-display text-xl font-semibold">Add a picture</h2>
        <p className="mt-1 text-xs text-mist/60">PNG or JPEG, up to {formatBytes(maxBytes)}. Details such as where a photo was taken are removed before it is published.</p>
        <div className="mt-4 grid gap-4 sm:grid-cols-2">
          <div className="text-sm">
            <label htmlFor="media-file">Picture</label>
            <input id="media-file" ref={fileRef} type="file" accept=".png,.jpg,.jpeg,image/png,image/jpeg" onChange={(e) => choose(e.target.files?.[0] ?? null)} aria-invalid={!!errors.file} aria-describedby={errors.file ? "media-file-err" : undefined}
              className="mt-1 block w-full text-xs text-mist/80 file:mr-3 file:cursor-pointer file:rounded-full file:border file:border-edge file:bg-navy file:px-4 file:py-2 file:text-sm file:text-white hover:file:border-signal" />
            {errors.file && <p id="media-file-err" role="alert" className="mt-1 text-xs text-danger">{errors.file}</p>}
          </div>
          <div className="text-sm">
            <label htmlFor="media-alt">Description <span className="text-signal">*</span></label>
            <input id="media-alt" value={alt} onChange={(e) => setAlt(e.target.value)} maxLength={200} aria-invalid={!!errors.alt} aria-describedby={`media-alt-help${errors.alt ? " media-alt-err" : ""}`} className={inputCls} />
            <p id="media-alt-help" className="mt-1 text-xs text-mist/60">What the picture shows, for people who cannot see it and for search engines. 3 to 200 characters.</p>
            {errors.alt && <p id="media-alt-err" role="alert" className="mt-1 text-xs text-danger">{errors.alt}</p>}
          </div>
        </div>
        {errors.form && <p role="alert" className="mt-3 text-sm text-danger">{errors.form}</p>}
        <button disabled={busy} className="mt-4 rounded-full bg-signal px-5 py-2 text-sm font-medium text-ink hover:bg-white disabled:opacity-60">{busy ? "Working…" : "Add picture"}</button>
      </form>

      <p role="status" className="mt-4 min-h-[1.25rem] text-sm text-success">{note}</p>
      {fallback && (
        <div className="mt-2 text-sm">
          <label htmlFor="media-copy">Your browser did not allow copying. Select this text and copy it:</label>
          <input id="media-copy" readOnly value={fallback} onFocus={(e) => e.currentTarget.select()} className={inputCls} />
        </div>
      )}

      {items.length === 0 ? (
        <p role="status" className="mt-6 rounded-2xl border border-dashed border-edge p-10 text-center text-sm text-mist/70">There are no pictures yet.</p>
      ) : (
        <ul aria-label="Pictures" className="mt-4 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {items.map((m) => (
            <li key={m.id} className="rounded-2xl border border-edge p-3 text-sm">
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img src={m.url} alt={m.alt} loading="lazy" width={m.width} height={m.height} className="h-40 w-full rounded-xl bg-ink object-contain" />
              <p className="mt-3 break-words font-medium">{m.name}</p>
              {editing?.id === m.id ? (
                <div className="mt-2">
                  <label htmlFor={`alt-${m.id}`} className="text-xs">Description</label>
                  <input id={`alt-${m.id}`} value={editing.alt} maxLength={200} onChange={(e) => setEditing({ id: m.id, alt: e.target.value })} className={inputCls} />
                  <div className="mt-2 flex gap-2">
                    <button type="button" disabled={busy} onClick={() => saveAlt(m)} className="rounded-full bg-signal px-4 py-1.5 text-xs font-medium text-ink disabled:opacity-60">Save</button>
                    <button type="button" disabled={busy} onClick={() => { setEditing(null); setRowError(null); }} className="rounded-full border border-edge px-4 py-1.5 text-xs">Cancel</button>
                  </div>
                </div>
              ) : (
                <p className="mt-1 break-words text-xs text-mist/80">{m.alt}</p>
              )}
              <p className="mt-1 text-xs text-mist/60">{m.kind === "png" ? "PNG" : "JPEG"} · {m.width}×{m.height} · {formatBytes(m.size)}{m.uploadedBy ? ` · ${m.uploadedBy}` : ""} · {formatDateTime(m.createdAt)}</p>
              <div className="mt-3 flex flex-wrap gap-2">
                <button type="button" onClick={() => copy(mediaMarkdown(m), "the article text")} aria-label={`Copy article text for ${m.name}`} className="rounded-full border border-edge px-3 py-1 text-xs hover:border-signal">Copy for an article</button>
                <button type="button" onClick={() => copy(mediaLine(m), "the image line")} aria-label={`Copy image line for ${m.name}`} className="rounded-full border border-edge px-3 py-1 text-xs hover:border-signal">Copy image line</button>
                <button type="button" onClick={() => { setEditing({ id: m.id, alt: m.alt }); setRowError(null); }} aria-label={`Change description of ${m.name}`} className="rounded-full border border-edge px-3 py-1 text-xs hover:border-signal">Edit description</button>
                {confirming !== m.id && <button type="button" onClick={() => { setConfirming(m.id); setRowError(null); }} aria-label={`Erase ${m.name}`} className="rounded-full border border-edge px-3 py-1 text-xs hover:border-danger">Erase</button>}
              </div>
              {confirming === m.id && (
                <div role="group" aria-label={`Confirm erasing ${m.name}`} className="mt-3 space-y-2 rounded-xl border border-danger/50 p-3 text-xs">
                  <p>This permanently deletes the picture. If a page still shows it, you will be told which one and nothing is deleted.</p>
                  <div className="flex gap-2">
                    <button type="button" disabled={busy} onClick={() => erase(m)} className="rounded-full border border-danger bg-danger/20 px-4 py-1.5 disabled:opacity-50">{busy ? "Erasing…" : "Yes, erase it"}</button>
                    <button type="button" disabled={busy} onClick={() => setConfirming(null)} className="rounded-full border border-edge px-4 py-1.5 disabled:opacity-50">Keep it</button>
                  </div>
                </div>
              )}
              {rowError?.id === m.id && <p role="alert" className="mt-2 text-xs text-danger">{rowError.text}</p>}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
