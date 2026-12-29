"use client";
import { useEffect, useId, useRef, useState } from "react";
import { checkFile, formatBytes, parseUploadConfig, uploadErrorMessage, type UploadConfig } from "@/lib/uploads";

type Item = { key: string; name: string; size: number; status: "uploading" | "ready" | "error"; id?: string; error?: string; abort?: AbortController };

/**
 * Optional file attachments for the inquiry form. Each file is uploaded as soon as it is chosen, so problems show up one file at
 * a time; the form then sends only the ids. It shows nothing at all when attachments are off or the settings cannot be read, so
 * the form never depends on it.
 */
export function AttachmentPicker({ onChange, onBusyChange, error }: { onChange: (ids: string[]) => void; onBusyChange?: (busy: boolean) => void; error?: string }) {
  const inputId = useId();
  const [cfg, setCfg] = useState<UploadConfig | null>(null);
  const [items, setItems] = useState<Item[]>([]);
  const [announce, setAnnounce] = useState("");
  const counter = useRef(0);
  const alive = useRef(true);

  useEffect(() => {
    alive.current = true;
    (async () => {
      try {
        const res = await fetch("/api/uploads/config", { cache: "no-store" });
        const cfg = parseUploadConfig(await res.json());
        if (alive.current) setCfg(cfg);
      } catch {
        /* the form works without attachments */
      }
    })();
    return () => { alive.current = false; };
  }, []);

  // Tell the form which files are ready, and whether it should wait for one that is still uploading.
  useEffect(() => { onChange(items.filter((i) => i.status === "ready" && i.id).map((i) => i.id as string)); }, [items, onChange]);
  useEffect(() => { onBusyChange?.(items.some((i) => i.status === "uploading")); }, [items, onBusyChange]);
  // Leaving the page cancels uploads that are still running.
  const itemsRef = useRef(items);
  itemsRef.current = items;
  useEffect(() => () => itemsRef.current.forEach((i) => i.abort?.abort()), []);

  if (!cfg) return null;

  const patch = (key: string, p: Partial<Item>) => setItems((cur) => cur.map((i) => (i.key === key ? { ...i, ...p } : i)));

  async function send(item: Item, file: File, controller: AbortController) {
    try {
      const form = new FormData();
      form.append("file", file, file.name);
      const res = await fetch("/api/uploads", { method: "POST", body: form, signal: controller.signal });
      const json = await res.json().catch(() => null);
      if (!alive.current) return;
      const id = (json as { data?: { id?: unknown } } | null)?.data?.id;
      if (res.ok && typeof id === "string") {
        patch(item.key, { status: "ready", id, abort: undefined });
        setAnnounce(`${file.name} attached.`);
      } else {
        const message = uploadErrorMessage(res.status, json);
        patch(item.key, { status: "error", error: message, abort: undefined });
        setAnnounce(`${file.name} could not be attached. ${message}`);
      }
    } catch {
      if (!alive.current || controller.signal.aborted) return;
      const message = "We could not reach our servers. Check your connection and try again.";
      patch(item.key, { status: "error", error: message, abort: undefined });
      setAnnounce(`${file.name} could not be attached. ${message}`);
    }
  }

  async function onPick(e: React.ChangeEvent<HTMLInputElement>) {
    const files = Array.from(e.target.files ?? []);
    e.target.value = ""; // so choosing the same file again works
    if (!cfg || files.length === 0) return;
    let slots = cfg.maxFiles - items.filter((i) => i.status !== "error").length;
    const queue: { item: Item; file: File; controller: AbortController }[] = [];
    const added: Item[] = [];
    for (const file of files) {
      const key = `f${++counter.current}`;
      const problem = slots <= 0 ? `You can attach up to ${cfg.maxFiles} files.` : checkFile(file, cfg);
      if (problem) {
        added.push({ key, name: file.name, size: file.size, status: "error", error: problem });
        continue;
      }
      slots--;
      const controller = new AbortController();
      const item: Item = { key, name: file.name, size: file.size, status: "uploading", abort: controller };
      added.push(item);
      queue.push({ item, file, controller });
    }
    setItems((cur) => [...cur, ...added]);
    setAnnounce(queue.length > 0 ? `Attaching ${queue.length} ${queue.length === 1 ? "file" : "files"}.` : "");
    for (const q of queue) await send(q.item, q.file, q.controller); // one at a time: kinder to slow connections
  }

  function remove(item: Item) {
    item.abort?.abort();
    setItems((cur) => cur.filter((i) => i.key !== item.key));
    setAnnounce(`${item.name} removed.`);
  }

  const help = `${cfg.accept.join(", ")}. Up to ${cfg.maxFiles} ${cfg.maxFiles === 1 ? "file" : "files"}, ${formatBytes(cfg.maxBytes)} each.`;
  return (
    <div className="text-sm">
      <label htmlFor={inputId}>Attachments (optional)</label>
      <p id={`${inputId}-help`} className="mt-1 text-xs text-mist/60">
        {help} Only attach what helps us understand the project. Only our team can open your files. If you do not send this form
        within {cfg.pendingHours} {cfg.pendingHours === 1 ? "hour" : "hours"}, they are deleted.
      </p>
      <input
        id={inputId} type="file" multiple accept={cfg.accept.join(",")} onChange={onPick}
        aria-describedby={`${inputId}-help${error ? ` ${inputId}-err` : ""}`} aria-invalid={error ? true : undefined}
        className="mt-2 block w-full text-xs text-mist/80 file:mr-3 file:cursor-pointer file:rounded-full file:border file:border-edge file:bg-navy file:px-4 file:py-2 file:text-sm file:text-white hover:file:border-signal"
      />
      {items.length > 0 && (
        <ul aria-label="Files to attach" className="mt-3 space-y-2">
          {items.map((i) => (
            <li key={i.key} className="flex items-start justify-between gap-3 rounded-lg border border-edge px-3 py-2">
              <div className="min-w-0">
                <p className="break-words">{i.name} <span className="text-xs text-mist/60">({formatBytes(i.size)})</span></p>
                {i.status === "uploading" && <p className="text-xs text-mist/60">Attaching…</p>}
                {i.status === "ready" && <p className="text-xs text-signal">Attached</p>}
                {i.status === "error" && <p className="text-xs text-danger">{i.error}</p>}
              </div>
              <button type="button" onClick={() => remove(i)} aria-label={`Remove ${i.name}`} className="shrink-0 rounded-full border border-edge px-3 py-1 text-xs hover:border-danger">Remove</button>
            </li>
          ))}
        </ul>
      )}
      <p role="status" aria-live="polite" className="sr-only">{announce}</p>
      {error && <p id={`${inputId}-err`} role="alert" className="mt-2 text-xs text-danger">{error}</p>}
    </div>
  );
}
