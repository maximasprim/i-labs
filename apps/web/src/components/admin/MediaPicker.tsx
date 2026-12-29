"use client";
import Link from "next/link";
import { useEffect, useId, useRef, useState } from "react";
import type { MediaItem } from "@/lib/admin/media";

type State = { status: "loading" } | { status: "ready"; items: MediaItem[]; total: number } | { status: "error"; message: string };

/**
 * A button that opens a dialog of pictures from the library; choosing one hands it to `onPick`. It uses the browser's own modal
 * dialog, which keeps keyboard focus inside, closes on Escape and returns focus to the button.
 */
export function MediaPicker({ onPick, label = "Add from the picture library" }: { onPick: (m: MediaItem) => void; label?: string }) {
  const ref = useRef<HTMLDialogElement>(null);
  const titleId = useId();
  const [open, setOpen] = useState(false);
  const [q, setQ] = useState("");
  const [page, setPage] = useState(1);
  const [state, setState] = useState<State>({ status: "loading" });

  useEffect(() => {
    if (!open) return;
    let cancelled = false;
    setState((s) => (page === 1 ? { status: "loading" } : s));
    (async () => {
      try {
        const res = await fetch(`/api/admin/media?${new URLSearchParams({ ...(q ? { q } : {}), page: String(page), pageSize: "12" })}`, { cache: "no-store" });
        const json = await res.json().catch(() => null);
        if (cancelled) return;
        if (res.status === 401) { window.location.href = "/admin/login?expired=1"; return; }
        if (!res.ok || !Array.isArray(json?.data)) {
          setState({ status: "error", message: res.status === 503 ? "The picture library needs file storage, which is not set up on this server." : res.status === 403 ? "You do not have access to the picture library." : "The pictures could not be loaded." });
          return;
        }
        setState((s) => ({ status: "ready", total: json.meta?.total ?? json.data.length, items: page > 1 && s.status === "ready" ? [...s.items, ...json.data] : json.data }));
      } catch {
        if (!cancelled) setState({ status: "error", message: "The pictures could not be loaded. Check your connection." });
      }
    })();
    return () => { cancelled = true; };
  }, [open, q, page]);

  function show() { setQ(""); setPage(1); setOpen(true); ref.current?.showModal(); }
  function close() { ref.current?.close(); }

  return (
    <>
      <button type="button" onClick={show} className="rounded-full border border-edge px-4 py-1.5 text-xs text-signal hover:border-signal">{label}</button>
      <dialog ref={ref} aria-labelledby={titleId} onClose={() => setOpen(false)} className="w-[min(46rem,94vw)] rounded-2xl border border-edge bg-navy p-5 text-mist backdrop:bg-black/70">
        {open && (
          <div>
            <div className="flex items-start justify-between gap-3">
              <h2 id={titleId} className="font-display text-xl font-semibold">Choose a picture</h2>
              <button type="button" onClick={close} className="rounded-full border border-edge px-3 py-1 text-xs hover:border-signal">Close</button>
            </div>
            <div className="mt-3 text-sm">
              <label htmlFor={`${titleId}-q`}>Search by name or description</label>
              <input id={`${titleId}-q`} type="search" value={q} maxLength={100} onChange={(e) => { setPage(1); setQ(e.target.value); }} className="mt-1 w-full rounded-lg border border-edge bg-ink px-3 py-2" />
            </div>
            <div aria-live="polite" className="mt-4 text-sm">
              {state.status === "loading" && <p className="text-mist/70">Loading pictures…</p>}
              {state.status === "error" && <p role="alert" className="text-danger">{state.message}</p>}
              {state.status === "ready" && state.items.length === 0 && (
                <p className="rounded-xl border border-dashed border-edge p-6 text-center text-mist/70">
                  {q ? "No pictures match this search." : <>No pictures yet. <Link href="/admin/media" className="text-signal underline">Add some in the library</Link>.</>}
                </p>
              )}
              {state.status === "ready" && state.items.length > 0 && (
                <ul className="grid grid-cols-2 gap-3 sm:grid-cols-3">
                  {state.items.map((m) => (
                    <li key={m.id}>
                      <button type="button" onClick={() => { onPick(m); close(); }} aria-label={`Use ${m.name}: ${m.alt}`} className="block w-full rounded-xl border border-edge p-2 text-left hover:border-signal">
                        {/* eslint-disable-next-line @next/next/no-img-element */}
                        <img src={m.url} alt="" loading="lazy" width={m.width} height={m.height} className="h-24 w-full rounded-lg bg-ink object-cover" />
                        <span className="mt-2 block truncate text-xs">{m.name}</span>
                        <span className="block truncate text-xs text-mist/60">{m.alt}</span>
                      </button>
                    </li>
                  ))}
                </ul>
              )}
              {state.status === "ready" && state.items.length < state.total && (
                <button type="button" onClick={() => setPage((p) => p + 1)} className="mt-4 rounded-full border border-edge px-4 py-1.5 text-xs hover:border-signal">Show more</button>
              )}
            </div>
          </div>
        )}
      </dialog>
    </>
  );
}
