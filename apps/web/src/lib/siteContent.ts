import { cleanLeadOptions, defaultLeadOptions, type LeadOptions } from "./leadOptions";
import { envCompany, mergeCompany, type ApiCompany, type Company } from "./company";
import { api } from "@/lib/api";
import { generalFaqs as defaultFaqs } from "@/data/faqs";
import { industries as defaultIndustries, type Industry } from "@/data/industries";
import { services as defaultServices, type Faq, type Service } from "@/data/services";
import { technologyGroups as defaultTechnology, type TechGroup } from "@/data/technologies";

// Services, industries, general questions and the technology catalogue are managed by staff in the admin area, and these
// loaders read them from the API. When the API cannot be reached, or answers with an empty list (for example a database
// that has not had the content migration yet), they return the built-in defaults, so the site never goes blank.
// Consequence worth knowing: archiving every service does not empty the site, it brings the defaults back.

type ApiService = {
  slug: string; title: string; summary: string; category: string; problem: string; solution: string;
  deliverables: string[]; technologies: string[]; featured: boolean; faqs: Faq[];
};
type ApiIndustry = { slug: string; name: string; summary: string; needs: string[]; serviceSlugs: string[] };
type ApiTechGroup = { category: string; items: string[] };

export function fromApiService(s: ApiService): Service {
  return { slug: s.slug, title: s.title, summary: s.summary, category: s.category, problem: s.problem, solution: s.solution, items: s.deliverables, tech: s.technologies, faqs: s.faqs, featured: s.featured };
}

export function fromApiIndustry(i: ApiIndustry): Industry {
  return { slug: i.slug, name: i.name, note: i.summary, needs: i.needs, services: i.serviceSlugs };
}

export async function getServices(): Promise<Service[]> {
  const r = await api<ApiService[]>("/services");
  return r.status === "ok" && Array.isArray(r.data) && r.data.length > 0 ? r.data.map(fromApiService) : defaultServices;
}

export async function getService(slug: string): Promise<Service | undefined> {
  return (await getServices()).find((s) => s.slug === slug);
}

export async function getIndustries(): Promise<Industry[]> {
  const r = await api<ApiIndustry[]>("/industries");
  return r.status === "ok" && Array.isArray(r.data) && r.data.length > 0 ? r.data.map(fromApiIndustry) : defaultIndustries;
}

export async function getIndustry(slug: string): Promise<Industry | undefined> {
  return (await getIndustries()).find((i) => i.slug === slug);
}

export async function getGeneralFaqs(): Promise<Faq[]> {
  const r = await api<Faq[]>("/faqs");
  return r.status === "ok" && Array.isArray(r.data) && r.data.length > 0 ? r.data : defaultFaqs;
}

export async function getTechnologyGroups(): Promise<TechGroup[]> {
  const r = await api<ApiTechGroup[]>("/technologies");
  return r.status === "ok" && Array.isArray(r.data) && r.data.length > 0 ? r.data.map((g) => ({ group: g.category, items: g.items })) : defaultTechnology;
}

/** Services grouped by category, in the order they first appear (the API already sorts by category and order). */
export function groupByCategory(services: Service[]): { category: string; services: Service[] }[] {
  const out: { category: string; services: Service[] }[] = [];
  for (const s of services) {
    const g = out.find((x) => x.category === s.category);
    if (g) g.services.push(s);
    else out.push({ category: s.category, services: [s] });
  }
  return out;
}

/** The company's contact details: what staff saved in the admin area, with the deployment settings behind it. Never throws. */
export async function getCompany(): Promise<Company> {
  const r = await api<ApiCompany>("/site/company");
  return mergeCompany(envCompany, r.status === "ok" ? r.data : null);
}

/** The budget ranges and timelines the forms offer: what staff saved, or the defaults. Never throws. */
export async function getLeadOptions(): Promise<LeadOptions> {
  const r = await api<unknown>("/site/lead-options");
  return r.status === "ok" ? cleanLeadOptions(r.data) : defaultLeadOptions;
}
