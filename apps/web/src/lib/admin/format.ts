export const formatDateTime = (iso: string | null | undefined) =>
  iso ? new Date(iso).toLocaleString("en-GB", { day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit", timeZone: "UTC" }) + " UTC" : "";

export const toInputDateTime = (iso: string | null | undefined) => (iso ? new Date(iso).toISOString().slice(0, 16) : "");

export const leadStatuses = ["new", "contacted", "qualified", "proposal", "won", "lost", "spam"] as const;

const actions: Record<string, string> = {
  "lead.updated": "updated a lead", "lead.note_added": "added a note to a lead", "leads.exported": "exported leads",
  "attachment.downloaded": "downloaded an attached file", "attachment.erased": "erased an attached file",
  "article.created": "created an article", "article.updated": "updated an article",
  "project.created": "created a project", "project.updated": "updated a project",
  "product.created": "created a product", "product.updated": "updated a product",
};
export const describeAction = (a: string) => actions[a] ?? a;

const sources: Record<string, string> = {
  website: "Website form", project_builder: "Project builder", assistant_brief: "Assistant brief", consultation: "Consultation booking",
};
/** Readable lead source. A "_consultation" suffix means a consultation was requested. */
export const sourceLabel = (source: string) => sources[source.replace(/_consultation$/, "")] ?? source.replace(/_/g, " ");
export const isConsultation = (source: string) => source === "consultation" || source.endsWith("_consultation");
