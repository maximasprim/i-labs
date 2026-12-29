import { site } from "@/config/site";

// The budget ranges and timelines visitors choose from. Staff manage them in the admin area (Settings); until they do, and
// whenever the API cannot be reached, the built-in defaults below are used so the forms always have choices to offer.
// These are guidance for the team, never a quote.
export type LeadOptions = { budgetRanges: string[]; timelines: string[] };

export const defaultLeadOptions: LeadOptions = { budgetRanges: [...site.budgetRanges], timelines: [...site.timelines] };

// The same rules the API applies when staff save a list. Repeated here because these labels become drop-down choices and, for the
// assistant, part of an AI prompt, so a list from any source is checked before it is used.
const SAFE = /^[^;<>"`\u0000-\u001f\u007f]{1,60}$/;

function cleanList(input: unknown, fallback: string[]): string[] {
  if (!Array.isArray(input) || input.length < 1 || input.length > 20) return fallback;
  const out: string[] = [];
  for (const v of input) {
    if (typeof v !== "string") return fallback;
    const label = v.replace(/\s+/g, " ").trim();
    if (!SAFE.test(label)) return fallback;
    if (!out.some((o) => o.toLowerCase() === label.toLowerCase())) out.push(label);
  }
  return out;
}

/** Each list is used only if it is wholly valid; otherwise that list falls back to the defaults. Never throws. */
export function cleanLeadOptions(input: unknown, fallback: LeadOptions = defaultLeadOptions): LeadOptions {
  const o = (input && typeof input === "object" ? input : {}) as Record<string, unknown>;
  return { budgetRanges: cleanList(o.budgetRanges, fallback.budgetRanges), timelines: cleanList(o.timelines, fallback.timelines) };
}
