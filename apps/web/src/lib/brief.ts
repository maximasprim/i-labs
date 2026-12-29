import { builderCategories, scopeThresholds } from "@/data/builder";

export type BriefInput = {
  category: string;
  features: string[];
  platforms: string[];
  objectives: string;
  audience: string;
  integrations: string[];
  timeline?: string;
  budgetRange?: string;
  extra?: string;
  requestConsultation?: boolean;
};

export function scopeSize(features: string[], platforms: string[], integrations: string[]): "Small" | "Medium" | "Large" {
  const points = features.length + platforms.length + integrations.length * 1.5;
  if (points <= scopeThresholds.small) return "Small";
  if (points <= scopeThresholds.medium) return "Medium";
  return "Large";
}

const list = (items: string[]) => (items.length ? items.map((i) => `- ${i}`).join("\n") : "- None selected");

/** Builds the structured requirements document. Generated the same way in the browser preview and on the server. */
export function buildRequirements(b: BriefInput): string {
  const cat = builderCategories.find((c) => c.id === b.category)?.label ?? b.category;
  return [
    "# Project requirements (preliminary)",
    "",
    "This document was generated from the visitor's selections. It is a starting point for discussion, not a quote or a commitment. Scope, timeline and cost are confirmed by the PriMus Solutions team.",
    "",
    "## Project type",
    cat,
    "",
    "## Objectives",
    b.objectives.trim(),
    "",
    "## Target audience",
    b.audience.trim(),
    "",
    "## Requested features",
    list(b.features),
    "",
    "## Platforms",
    list(b.platforms),
    "",
    "## Integrations",
    list(b.integrations),
    "",
    "## Delivery preferences",
    `- Preferred timeline: ${b.timeline || "Not specified"}`,
    `- Budget range: ${b.budgetRange || "Not specified"}`,
    `- Indicative scope size: ${scopeSize(b.features, b.platforms, b.integrations)} (preliminary, based on the number of selections)`,
    "",
    "## Additional requirements",
    b.extra?.trim() || "None provided",
    "",
    "## Next step",
    b.requestConsultation ? "The visitor asked for a consultation." : "The visitor submitted this brief for review.",
  ].join("\n");
}
