// One description per content type drives its form, list and conversions.
export type FieldType = "text" | "textarea" | "select" | "datetime" | "lines" | "csv" | "images" | "number" | "url" | "checkbox";
/** `library` adds a button that picks a picture from the picture library: a line in an image list, Markdown at the cursor, or a single address. */
export type Field = { name: string; label: string; type: FieldType; options?: { value: string; label: string }[]; help?: string; rows?: number; required?: boolean; library?: "images" | "markdown" | "single" };
export type EntityKey = "articles" | "projects" | "products" | "services" | "industries" | "faqs" | "technologies";
export type Entity = { key: EntityKey; singular: string; plural: string; publicPath?: (slug: string) => string; fields: Field[]; defaults: Record<string, string> };

const status = (opts: string[]) => opts.map((v) => ({ value: v, label: v[0].toUpperCase() + v.slice(1) }));

export const entities: Record<EntityKey, Entity> = {
  articles: {
    key: "articles", singular: "article", plural: "Articles", publicPath: (s) => `/insights/${s}`, defaults: { status: "draft" },
    fields: [
      { name: "title", label: "Title", type: "text", required: true },
      { name: "slug", label: "Web address", type: "text", help: "Leave blank to create it from the title. Lowercase letters, numbers and hyphens." },
      { name: "excerpt", label: "Excerpt", type: "textarea", rows: 3, help: "Shown in article lists. Up to 500 characters." },
      { name: "bodyMd", label: "Article (Markdown)", type: "textarea", rows: 18, help: "Headings, lists, links and code are supported. Raw HTML is never displayed. Use the picture button to add a picture where your cursor is.", library: "markdown" },
      { name: "categoryName", label: "Category", type: "text" },
      { name: "tags", label: "Tags", type: "csv", help: "Separate with commas. Up to 10." },
      { name: "status", label: "Status", type: "select", options: status(["draft", "scheduled", "published", "archived"]), help: "Scheduled articles go live automatically at the time below." },
      { name: "publishAt", label: "Publish time (UTC)", type: "datetime", help: "Required for scheduled articles." },
      { name: "canonicalUrl", label: "Canonical link", type: "url", help: "Only if the article was first published elsewhere." },
      { name: "metaDescription", label: "Search description", type: "textarea", rows: 2, help: "Up to 200 characters; about 155 works best." },
      { name: "readingMinutes", label: "Reading time (minutes)", type: "number", help: "Leave blank to calculate it." },
    ],
  },
  projects: {
    key: "projects", singular: "project", plural: "Projects", publicPath: (s) => `/work/${s}`, defaults: { status: "draft", designation: "demonstration" },
    fields: [
      { name: "name", label: "Project name", type: "text", required: true },
      { name: "slug", label: "Web address", type: "text", help: "Leave blank to create it from the name." },
      { name: "designation", label: "What is this?", type: "select", options: [{ value: "client", label: "Client project" }, { value: "internal_product", label: "Internal product" }, { value: "demonstration", label: "Demonstration" }], help: "Shown to visitors, so choose accurately." },
      { name: "industrySlug", label: "Industry (code)", type: "text", help: "For example fintech, healthcare, ngo. Used by the public filter." },
      { name: "solutionType", label: "Solution type (code)", type: "text", help: "For example platform, mobile-app. Used by the public filter." },
      { name: "challenge", label: "Challenge", type: "textarea", rows: 5 },
      { name: "solution", label: "Solution", type: "textarea", rows: 5 },
      { name: "results", label: "Results", type: "textarea", rows: 4, help: "Only verified, measurable outcomes. Leave blank if there are none to report." },
      { name: "externalUrl", label: "Project link", type: "url" },
      { name: "technologies", label: "Technologies", type: "csv", help: "Separate with commas. Up to 15." },
      { name: "images", label: "Images", type: "images", rows: 4, library: "images", help: "One per line: the picture address | description of the picture. Use the picture button to add one from the library, or type a full https:// link." },
      { name: "status", label: "Status", type: "select", options: status(["draft", "published", "archived"]), help: "Published projects need a challenge and a solution." },
    ],
  },
  products: {
    key: "products", singular: "product", plural: "Products", publicPath: (s) => `/innovation-lab/${s}`, defaults: { status: "draft", stage: "concept", ownership: "owned" },
    fields: [
      { name: "name", label: "Product name", type: "text", required: true },
      { name: "slug", label: "Web address", type: "text", help: "Leave blank to create it from the name." },
      { name: "category", label: "Category", type: "text", required: true, help: "For example AI tool, SaaS platform." },
      { name: "industrySlug", label: "Industry (code)", type: "text" },
      { name: "problem", label: "Problem it solves", type: "textarea", rows: 4 },
      { name: "features", label: "Key features", type: "lines", rows: 5, help: "One per line. Up to 12." },
      { name: "techStack", label: "Technology", type: "csv", help: "Separate with commas." },
      { name: "stage", label: "Stage", type: "select", options: status(["concept", "prototype", "beta", "live"]) },
      { name: "ownership", label: "Ownership", type: "select", options: [{ value: "owned", label: "PriMus product" }, { value: "client", label: "Client solution" }, { value: "experimental", label: "Experimental prototype" }, { value: "third_party", label: "Third-party integration" }], help: "Shown to visitors." },
      { name: "websiteUrl", label: "Product website", type: "url" },
      { name: "demoUrl", label: "Demo link", type: "url" },
      { name: "logoUrl", label: "Logo", type: "url", library: "single", help: "A picture from the library, or a full https:// link." },
      { name: "images", label: "Images", type: "images", rows: 4, library: "images", help: "One per line: the picture address | description of the picture. Use the picture button to add one from the library, or type a full https:// link." },
      { name: "status", label: "Status", type: "select", options: status(["draft", "published", "archived"]), help: "A Live product that is published needs a website or demo link." },
    ],
  },

  services: {
    key: "services", singular: "service", plural: "Services", publicPath: (s) => `/services/${s}`, defaults: { status: "draft", sortOrder: "100", featured: "false" },
    fields: [
      { name: "title", label: "Service name", type: "text", required: true },
      { name: "slug", label: "Web address", type: "text", help: "Leave blank to create it from the name. Changing it later also updates the industries that link to it, but old links to the page will stop working." },
      { name: "category", label: "Category", type: "text", required: true, help: "The group it is shown under on the services page, for example Build or Data & AI. A new name creates a new group." },
      { name: "summary", label: "Summary", type: "textarea", rows: 3, required: true, help: "Shown on cards and in search results. 10 to 300 characters." },
      { name: "problem", label: "The problem", type: "textarea", rows: 4, help: "What your clients struggle with. Required to publish. Do not claim results or experience you cannot verify." },
      { name: "solution", label: "How we help", type: "textarea", rows: 4, help: "Required to publish. No prices, timelines or certifications unless they are confirmed." },
      { name: "deliverables", label: "What we deliver", type: "lines", rows: 6, help: "One per line. Up to 12. At least one is required to publish." },
      { name: "technologies", label: "Technologies", type: "csv", help: "Separate with commas. Up to 15." },
      { name: "featured", label: "Show on the home page", type: "checkbox", help: "Featured services appear in the home page grid. Every published service appears on the services page." },
      { name: "sortOrder", label: "Order", type: "number", help: "Lower numbers come first within the category." },
      { name: "status", label: "Status", type: "select", options: status(["draft", "published", "archived"]), help: "Only published services are visible on the website." },
    ],
  },
  industries: {
    key: "industries", singular: "industry", plural: "Industries", publicPath: (s) => `/industries/${s}`, defaults: { status: "draft", sortOrder: "100" },
    fields: [
      { name: "name", label: "Industry name", type: "text", required: true },
      { name: "slug", label: "Web address", type: "text", help: "Leave blank to create it from the name. Up to 40 characters." },
      { name: "summary", label: "How technology helps", type: "textarea", rows: 3, required: true, help: "5 to 300 characters. Describe needs, not experience you cannot verify." },
      { name: "needs", label: "Typical needs", type: "lines", rows: 5, help: "One per line. Up to 10. At least one is required to publish." },
      { name: "serviceSlugs", label: "Related services", type: "csv", help: "The web addresses of services, separated by commas, for example web-development, ai-ml. They must exist." },
      { name: "sortOrder", label: "Order", type: "number", help: "Lower numbers come first." },
      { name: "status", label: "Status", type: "select", options: status(["draft", "published", "archived"]) },
    ],
  },
  faqs: {
    key: "faqs", singular: "question", plural: "Questions", defaults: { status: "draft", sortOrder: "100" },
    fields: [
      { name: "question", label: "Question", type: "text", required: true },
      { name: "answer", label: "Answer", type: "textarea", rows: 5, required: true, help: "Plain text, up to 2000 characters. No prices or promises you cannot keep." },
      { name: "serviceSlug", label: "Service (web address)", type: "text", help: "Leave empty for a general question, shown on the contact page. Or enter a service address such as cybersecurity to show it on that service page." },
      { name: "sortOrder", label: "Order", type: "number", help: "Lower numbers come first." },
      { name: "status", label: "Status", type: "select", options: status(["draft", "published", "archived"]), help: "A question about a service is visible only while that service is published." },
    ],
  },
  technologies: {
    key: "technologies", singular: "technology", plural: "Technologies", defaults: { status: "draft", sortOrder: "100" },
    fields: [
      { name: "name", label: "Technology", type: "text", required: true, help: "For example Next.js. Names that differ only in capitals or punctuation count as the same." },
      { name: "category", label: "Group", type: "text", required: true, help: "The group it is shown under on the home page, for example Frontend. Use the exact name of an existing group to add to it." },
      { name: "sortOrder", label: "Order", type: "number", help: "Lower numbers come first. A group appears in the order of its first technology." },
      { name: "status", label: "Status", type: "select", options: status(["draft", "published", "archived"]) },
    ],
  },
};

const split = (v: string, sep: RegExp) => v.split(sep).map((x) => x.trim()).filter(Boolean);

/** Form text -> API payload. Empty optional values are omitted so the API applies its defaults. */
export function toPayload(entity: Entity, values: Record<string, string>): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const f of entity.fields) {
    const v = (values[f.name] ?? "").toString();
    switch (f.type) {
      case "lines": out[f.name] = split(v, /\r?\n/); break;
      case "csv": out[f.name] = split(v, /,/); break;
      case "images":
        out[f.name] = split(v, /\r?\n/).map((line) => {
          const i = line.indexOf("|");
          return i === -1 ? { url: line.trim(), alt: "" } : { url: line.slice(0, i).trim(), alt: line.slice(i + 1).trim() };
        });
        break;
      case "number": if (v.trim() !== "") out[f.name] = Number(v); break;
      case "checkbox": out[f.name] = v === "true"; break;
      case "datetime": if (v) out[f.name] = new Date(v.length === 16 ? `${v}:00Z` : v).toISOString(); break;
      default: out[f.name] = v.trim();
    }
  }
  return out;
}

const pad = (n: number) => String(n).padStart(2, "0");

/** API record -> form text. */
export function fromRecord(entity: Entity, rec: Record<string, unknown>): Record<string, string> {
  const out: Record<string, string> = { ...entity.defaults };
  for (const f of entity.fields) {
    const v = rec[f.name];
    if (v === null || v === undefined) continue;
    switch (f.type) {
      case "lines": out[f.name] = (v as string[]).join("\n"); break;
      case "csv": out[f.name] = (v as string[]).join(", "); break;
      case "images": out[f.name] = (v as { url: string; alt: string }[]).map((i) => `${i.url} | ${i.alt}`).join("\n"); break;
      case "datetime": {
        const d = new Date(v as string);
        out[f.name] = `${d.getUTCFullYear()}-${pad(d.getUTCMonth() + 1)}-${pad(d.getUTCDate())}T${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}`;
        break;
      }
      default: out[f.name] = String(v);
    }
  }
  return out;
}
