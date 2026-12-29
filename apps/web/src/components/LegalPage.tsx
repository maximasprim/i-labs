import { site } from "@/config/site";

export function LegalPage({ title, updated, children }: { title: string; updated: string; children: React.ReactNode }) {
  return (
    <article className="mx-auto max-w-3xl px-5 py-16">
      <h1 className="font-display text-4xl font-semibold">{title}</h1>
      <p className="mt-2 text-sm text-mist/60">Last updated {updated}</p>
      <p role="note" className="mt-6 rounded-lg border border-volt/50 bg-navy p-4 text-sm text-mist/80">
        Draft for legal review. This text describes how the site currently works. {site.name} should have it reviewed by a qualified lawyer, and fill in the company details below, before relying on it.
      </p>
      <div className="mt-8 space-y-4 text-mist/80 [&_h2]:mt-8 [&_h2]:font-display [&_h2]:text-xl [&_h2]:font-semibold [&_h2]:text-white [&_ul]:list-disc [&_ul]:space-y-1 [&_ul]:pl-5">{children}</div>
    </article>
  );
}
