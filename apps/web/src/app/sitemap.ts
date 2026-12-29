import type { MetadataRoute } from "next";
import { getIndustries, getServices } from "@/lib/siteContent";
import { site } from "@/config/site";
import { allSlugs } from "@/lib/api";

// Always built from the (tag-refreshed) content cache, so a service or article that staff publish or archive shows up in the sitemap at once.
// A statically built sitemap would be frozen at whatever the content was when the site was built.
export const dynamic = "force-dynamic";

export default async function sitemap(): Promise<MetadataRoute.Sitemap> {
  const [services, industries] = await Promise.all([getServices(), getIndustries()]);
  const pages = [
    "", "/about", "/contact", "/services", "/industries", "/start-a-project", "/project-builder", "/book-a-consultation", "/work", "/innovation-lab", "/academy", "/insights", "/privacy", "/terms", "/cookies",
    ...services.map((s) => `/services/${s.slug}`),
    ...industries.map((i) => `/industries/${i.slug}`),
  ];
  if (site.careers.enabled) pages.push("/careers");
  const [projects, products, articles] = await Promise.all([allSlugs("/projects"), allSlugs("/products"), allSlugs("/articles")]);
  pages.push(...projects.map((s) => `/work/${s}`), ...products.map((s) => `/innovation-lab/${s}`), ...articles.map((s) => `/insights/${s}`));
  return pages.map((p) => ({ url: `${site.url}${p}` }));
}
