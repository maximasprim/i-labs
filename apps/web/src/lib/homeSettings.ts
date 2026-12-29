export type HomeCopy = { heroTitle: string; heroText: string; ctaTitle: string; ctaText: string; hidden: string[] };
const none: HomeCopy = { heroTitle: "", heroText: "", ctaTitle: "", ctaText: "", hidden: [] };

/** Staff wording for the home page. Any problem falls back to the built-in page. */
export async function homeCopy(): Promise<HomeCopy> {
  try {
    const res = await fetch(`${process.env.API_BASE_URL ?? "http://localhost:8080"}/api/v1/site/home`, { next: { revalidate: 60, tags: ["content"] }, signal: AbortSignal.timeout(5000) });
    const data = res.ok ? (await res.json()).data : null;
    return Array.isArray(data?.hidden) ? data : none;
  } catch {
    return none;
  }
}
