"use client";
import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { onConsentChange, optOutSignal, readConsent, REOPEN_EVENT, writeConsent, type Consent } from "@/lib/consent";
import { track } from "@/lib/analytics";

export type AnalyticsConfig = { enabled: false } | { enabled: true; domain: string; scriptSrc: string };
const IGNORE_KEY = "plausible_ignore"; // the analytics script's own switch: when "true" it sends nothing

export function AnalyticsProvider({ config }: { config: AnalyticsConfig }) {
  const [consent, setConsent] = useState<Consent>("unset");
  const [ready, setReady] = useState(false);
  const [panel, setPanel] = useState(false);
  const [signal, setSignal] = useState(false);
  const loaded = useRef(false);
  const firstButton = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    if (!config.enabled) return;
    const sync = () => { setConsent(readConsent()); setSignal(optOutSignal()); };
    sync(); setReady(true);
    const off = onConsentChange(sync);
    const reopen = () => { sync(); setPanel(true); };
    window.addEventListener(REOPEN_EVENT, reopen);
    return () => { off(); window.removeEventListener(REOPEN_EVENT, reopen); };
  }, [config.enabled]);

  // Load the script only once the visitor has said yes. Saying no later switches it off for the rest of the visit and after.
  useEffect(() => {
    if (!config.enabled) return;
    try { if (consent === "granted") localStorage.removeItem(IGNORE_KEY); else localStorage.setItem(IGNORE_KEY, "true"); } catch { /* storage blocked */ }
    if (consent !== "granted" || loaded.current) return;
    loaded.current = true;
    const w = window as unknown as { plausible?: { (...a: unknown[]): void; q?: unknown[] } };
    w.plausible = w.plausible || function (...a: unknown[]) { (w.plausible!.q = w.plausible!.q || []).push(a); };
    const s = document.createElement("script");
    s.defer = true; s.src = config.scriptSrc; s.dataset.domain = config.domain;
    document.head.appendChild(s);
  }, [config, consent]);

  // Buttons and links marked data-track="where" report a click. Only the label is sent, never anything about the visitor.
  useEffect(() => {
    if (!config.enabled) return;
    const onClick = (e: MouseEvent) => {
      const el = (e.target as Element | null)?.closest?.("[data-track]");
      const where = el?.getAttribute("data-track");
      if (where) track("cta_click", { location: where });
    };
    document.addEventListener("click", onClick);
    return () => document.removeEventListener("click", onClick);
  }, [config.enabled]);

  useEffect(() => { if (panel) firstButton.current?.focus(); }, [panel]);

  if (!config.enabled || !ready) return null;
  const undecided = consent === "unset" && !signal;
  if (!undecided && !panel) return null;
  const choose = (c: "granted" | "denied") => { writeConsent(c); setPanel(false); };

  return (
    <section role="region" aria-label="Analytics preferences" className="fixed bottom-20 left-3 right-3 z-40 rounded-2xl sm:right-auto sm:max-w-md border border-edge bg-navy p-5 shadow-xl">
      <h2 className="font-display text-base font-semibold">Help us improve this site?</h2>
      {signal ? (
        <p className="mt-2 text-sm text-mist/80">Your browser is sending a do-not-track signal, so analytics stay off.</p>
      ) : (
        <p className="mt-2 text-sm text-mist/80">With your permission we count which pages and buttons are used. We never send what you type into forms. You can change your mind at any time from Cookie preferences in the footer. See our <Link className="underline" href="/cookies">Cookie Policy</Link>.</p>
      )}
      <div className="mt-4 flex flex-wrap gap-3">
        {!signal && <button ref={firstButton} type="button" onClick={() => choose("granted")} className="rounded-full border border-edge px-5 py-2 text-sm font-medium hover:border-signal">Accept analytics</button>}
        <button ref={signal ? firstButton : undefined} type="button" onClick={() => choose("denied")} className="rounded-full border border-edge px-5 py-2 text-sm font-medium hover:border-signal">{signal ? "Close" : "Decline"}</button>
      </div>
    </section>
  );
}
