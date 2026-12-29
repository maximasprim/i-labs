export const formatDate = (iso: string) =>
  new Date(iso).toLocaleDateString("en-GB", { day: "numeric", month: "long", year: "numeric", timeZone: "UTC" });

export const humanize = (s: string) => s.replace(/[-_]/g, " ").replace(/^\w/, (c) => c.toUpperCase());

export const designationLabel: Record<string, string> = {
  client: "Client project", internal_product: "Internal product", demonstration: "Demonstration",
};
export const stageLabel: Record<string, string> = { concept: "Concept", prototype: "Prototype", beta: "Beta", live: "Live" };
export const ownershipLabel: Record<string, string> = {
  owned: "PriMus product", client: "Client solution", experimental: "Experimental prototype", third_party: "Third-party integration",
};
