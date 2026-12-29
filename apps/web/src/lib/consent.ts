// The visitor's analytics choice. Stored in this browser's localStorage (not a cookie) and never sent anywhere.
// "unset" means they have not chosen yet, and until they do, analytics stay off.
export type Consent = "granted" | "denied" | "unset";
const KEY = "primus-analytics-consent-v1";
const EVENT = "primus:consent-changed";
export const REOPEN_EVENT = "primus:consent-reopen";

/** A browser-level "do not track me" signal (Global Privacy Control or Do Not Track). We treat it as a refusal and never ask. */
export function optOutSignal(): boolean {
  if (typeof navigator === "undefined") return false;
  const n = navigator as Navigator & { globalPrivacyControl?: boolean; msDoNotTrack?: string };
  return n.globalPrivacyControl === true || n.doNotTrack === "1" || n.msDoNotTrack === "1" || (typeof window !== "undefined" && (window as unknown as { doNotTrack?: string }).doNotTrack === "1");
}

export function readConsent(): Consent {
  if (optOutSignal()) return "denied";
  try {
    const v = localStorage.getItem(KEY);
    return v === "granted" || v === "denied" ? v : "unset";
  } catch { return "unset"; } // storage blocked: behave as if the visitor has not agreed
}

export function writeConsent(c: "granted" | "denied") {
  try { localStorage.setItem(KEY, c); } catch { /* the choice just will not persist */ }
  window.dispatchEvent(new Event(EVENT));
}

export function onConsentChange(fn: () => void) {
  window.addEventListener(EVENT, fn);
  return () => window.removeEventListener(EVENT, fn);
}
export const reopenConsent = () => window.dispatchEvent(new Event(REOPEN_EVENT));
