import { defaultLeadOptions, type LeadOptions } from "./leadOptions";
import { z } from "@/lib/zod";
import { builderCategories, builderIntegrations, builderPlatforms } from "@/data/builder";

export const BRIEF_KEY = "pm_brief_prefill";

const raw = z.object({
  category: z.string().max(20),
  features: z.array(z.string().max(80)).max(20),
  platforms: z.array(z.string().max(80)).max(10),
  integrations: z.array(z.string().max(80)).max(12),
  objectives: z.string().max(1500),
  audience: z.string().max(500),
  timeline: z.string().max(60),
  budgetRange: z.string().max(60),
  extra: z.string().max(1500),
}).strict();

export type BriefPrefill = z.infer<typeof raw>;

const only = (values: string[], allowed: readonly string[]) => values.filter((v, i) => allowed.includes(v) && values.indexOf(v) === i);

/** Validates a brief against the real builder options. Used for anything read back from browser storage, which a visitor could have edited. */
export function sanitizePrefill(input: unknown, options: LeadOptions = defaultLeadOptions): BriefPrefill | null {
  const parsed = raw.safeParse(input);
  if (!parsed.success) return null;
  const b = parsed.data;
  const cat = builderCategories.find((c) => c.id === b.category);
  return {
    category: cat ? cat.id : "",
    features: cat ? only(b.features, cat.features) : [],
    platforms: only(b.platforms, builderPlatforms),
    integrations: only(b.integrations, builderIntegrations),
    objectives: b.objectives.trim(),
    audience: b.audience.trim(),
    timeline: options.timelines.includes(b.timeline) ? b.timeline : "",
    budgetRange: options.budgetRanges.includes(b.budgetRange) ? b.budgetRange : "",
    extra: b.extra.trim(),
  };
}

export function saveBriefPrefill(brief: unknown) {
  try { sessionStorage.setItem(BRIEF_KEY, JSON.stringify(brief)); } catch { /* blocked storage: the builder just opens empty */ }
}

/** Read once, then removed. Returns null if absent, malformed or tampered with. */
export function takeBriefPrefill(options: LeadOptions = defaultLeadOptions): BriefPrefill | null {
  try {
    const text = sessionStorage.getItem(BRIEF_KEY);
    sessionStorage.removeItem(BRIEF_KEY);
    if (!text || text.length > 20000) return null;
    return sanitizePrefill(JSON.parse(text), options);
  } catch {
    return null;
  }
}

export type BriefResult = { ok: true; brief: BriefPrefill; mode: string } | { ok: false; kind: "expired" | "nothing" | "rate" | "unavailable" };

export async function requestBrief(sessionId: string, options: LeadOptions = defaultLeadOptions): Promise<BriefResult> {
  try {
    const res = await fetch("/api/assistant/brief", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ sessionId }) });
    if (res.status === 404) return { ok: false, kind: "expired" };
    if (res.status === 422) return { ok: false, kind: "nothing" };
    if (res.status === 429) return { ok: false, kind: "rate" };
    if (!res.ok) return { ok: false, kind: "unavailable" };
    const json = await res.json();
    const brief = sanitizePrefill(json?.data?.brief, options);
    return brief ? { ok: true, brief, mode: String(json.data.mode ?? "fallback") } : { ok: false, kind: "unavailable" };
  } catch {
    return { ok: false, kind: "unavailable" };
  }
}
