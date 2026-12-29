export type Meta = { page: number; pageSize: number; total: number };
export type Image = { url: string; alt: string };
export type Facet = { slug: string; name: string };
export type Link = { slug: string; title: string };

export type Project = {
  slug: string; name: string; designation: "client" | "internal_product" | "demonstration"; industrySlug: string; solutionType: string;
  challenge: string; solution: string; results: string; externalUrl: string; images: Image[]; technologies: string[]; updatedAt: string;
};
export type Product = {
  slug: string; name: string; logoUrl: string; category: string; industrySlug: string; problem: string; features: string[]; techStack: string[];
  images: Image[]; stage: "concept" | "prototype" | "beta" | "live"; ownership: "owned" | "client" | "experimental" | "third_party";
  websiteUrl: string; demoUrl: string; updatedAt: string; relatedProjects?: Link[]; relatedArticles?: Link[];
};
export type Article = {
  slug: string; title: string; excerpt: string; bodyMd?: string; authorName: string; authorBio?: string; categorySlug: string; categoryName: string;
  tags: string[]; readingMinutes: number; canonicalUrl?: string; metaDescription?: string; publishedAt: string; updatedAt: string;
};
