// Company details and notification recipients, as the admin screens edit them.
export type CompanyDetails = { email: string; phone: string; address: string; social: { linkedin: string; github: string; x: string } };
export type NotificationSettings = { recipients: string[]; fallback: string[]; source: "saved" | "deployment" | "none" };

export const emptyCompany: CompanyDetails = { email: "", phone: "", address: "", social: { linkedin: "", github: "", x: "" } };

/** One address per line or separated by commas, semicolons or spaces. Blank entries are dropped; the server does the real checking. */
export function parseRecipients(text: string): string[] {
  return text.split(/[\s,;]+/).map((s) => s.trim()).filter(Boolean);
}

export const recipientsText = (list: string[]) => list.join("\n");

export function sourceNote(n: Pick<NotificationSettings, "source" | "fallback">): string {
  if (n.source === "saved") return "Internal notifications go to the list above.";
  if (n.source === "deployment") return `The list above is empty, so notifications go to the address set when the site was deployed (${n.fallback.join(", ")}).`;
  return "No one is set to receive internal notifications. Add at least one address so new inquiries are not missed.";
}

/** The server reports problems per field, for example { "social.linkedin": "..." }. Returns them keyed by field. */
export function fieldErrors(json: unknown): Record<string, string> {
  const f = (json as { error?: { fields?: Record<string, unknown> } })?.error?.fields;
  const out: Record<string, string> = {};
  if (f && typeof f === "object") for (const [k, v] of Object.entries(f)) if (typeof v === "string") out[k] = v;
  return out;
}

// ---- budget ranges and timelines ----
export type LeadOptionSettings = {
  budgetRanges: string[]; timelines: string[]; isDefault: boolean; defaults: { budgetRanges: string[]; timelines: string[] };
  rescored?: number; unscored?: string[]; // only in the reply to a save
};

/** One choice per line. Commas are part of a choice ("$5,000 to $15,000"), so only line breaks separate them. Blank lines are dropped. */
export function parseChoices(text: string): string[] {
  return text.split(/\r?\n/).map((s) => s.replace(/\s+/g, " ").trim()).filter(Boolean);
}
export const choicesText = (list: string[]) => list.join("\n");

/** What to tell staff after a save, in plain words. */
export function savedNote(r: Pick<LeadOptionSettings, "rescored" | "unscored">): string {
  const parts = ["Saved."];
  if (typeof r.rescored === "number") parts.push(`${r.rescored === 1 ? "1 lead was" : `${r.rescored} leads were`} rescored.`);
  if (r.unscored?.length) parts.push(`New choices start with 0 scoring points until you set them under Lead scoring: ${r.unscored.join(", ")}.`);
  return parts.join(" ");
}
