import Link from "next/link";
import { site } from "@/config/site";

// The six areas of expertise from the brief. These describe what the company offers, not past results.
// Each links to its service page when that service is currently published, and to the services list otherwise.
const areas: { label: string; slug: string }[] = [
  { label: "Software Engineering", slug: "custom-software" },
  { label: "Artificial Intelligence", slug: "ai-ml" },
  { label: "Cloud & Infrastructure", slug: "cloud-devops" },
  { label: "Cybersecurity", slug: "cybersecurity" },
  { label: "Digital Transformation", slug: "it-consulting" },
  { label: "Technology Training", slug: "training" },
];

export function CapabilitiesStrip({ publishedSlugs }: { publishedSlugs: string[] }) {
  const have = new Set(publishedSlugs);
  return (
    <section aria-labelledby="capabilities-heading" className="border-y border-edge/60 bg-navy/30">
      <div className="mx-auto max-w-6xl px-5 py-8">
        <h2 id="capabilities-heading" className="text-xs font-semibold uppercase tracking-widest text-mist/60">Areas of expertise</h2>
        <ul className="mt-4 grid grid-cols-2 gap-x-6 gap-y-3 sm:grid-cols-3 lg:grid-cols-6">
          {areas.map((a) => (
            <li key={a.label}>
              <Link className="font-display text-sm font-medium hover:text-signal" href={have.has(a.slug) ? `/services/${a.slug}` : "/services"}>{a.label}</Link>
            </li>
          ))}
        </ul>
        {site.trustElements.length > 0 && (
          <ul className="mt-6 flex flex-wrap gap-x-8 gap-y-2 border-t border-edge/60 pt-4 text-sm text-mist/70">
            {site.trustElements.map((t) => <li key={t.label}><strong className="text-white">{t.label}</strong>: {t.detail}</li>)}
          </ul>
        )}
      </div>
    </section>
  );
}
