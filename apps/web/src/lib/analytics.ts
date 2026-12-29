import { optOutSignal, readConsent } from "./consent";

// Only these events can be sent, with only these properties. Anything else is dropped, so a future change cannot start leaking
// form contents, names or email addresses into analytics by accident.
export const EVENTS = ["cta_click", "service_view", "article_view", "project_form_start", "project_form_complete", "consultation_request", "assistant_open"] as const;
export type EventName = (typeof EVENTS)[number];
const PROP_KEYS = ["location", "slug"] as const;
// Short labels and slugs only: letters, digits, space, dot, colon, dash and underscore. No "@", so an email address cannot pass.
const SAFE = /^[A-Za-z0-9 _.:-]{1,60}$/;

export function sanitize(props?: Record<string, unknown>): Record<string, string> | undefined {
  if (!props) return undefined;
  const out: Record<string, string> = {};
  for (const k of PROP_KEYS) {
    const v = props[k];
    if (typeof v === "string" && SAFE.test(v)) out[k] = v;
  }
  return Object.keys(out).length ? out : undefined;
}

type Plausible = (name: string, opts?: { props: Record<string, string> }) => void;

/** Sends an event only when analytics is running AND the visitor has agreed. Otherwise it does nothing, and never throws. */
export function track(name: EventName, props?: Record<string, unknown>) {
  if (typeof window === "undefined" || !(EVENTS as readonly string[]).includes(name)) return;
  if (optOutSignal() || readConsent() !== "granted") return;
  const fn = (window as unknown as { plausible?: Plausible }).plausible;
  if (typeof fn !== "function") return;
  const clean = sanitize(props);
  try { fn(name, clean ? { props: clean } : undefined); } catch { /* analytics must never break the page */ }
}
