import { TrackView } from "@/components/analytics/TrackView";
import Link from "next/link";
import { notFound } from "next/navigation";
import type { Metadata } from "next";
import { api } from "@/lib/api";
import type { Article } from "@/lib/types";
import { formatDate } from "@/lib/format";
import { breadcrumb } from "@/lib/jsonld";
import { JsonLd } from "@/components/JsonLd";
import { Markdown } from "@/components/Markdown";
import { site } from "@/config/site";

export const revalidate = 60;
type Detail = { article: Article; related: Article[] };

export async function generateMetadata(props: { params: Promise<{ slug: string }> }): Promise<Metadata> {
  const params = await props.params;
  const r = await api<Detail>(`/articles/${params.slug}`);
  if (r.status !== "ok") return {};
  const a = r.data.article;
  return {
    title: a.title,
    description: a.metaDescription || a.excerpt || undefined,
    alternates: { canonical: a.canonicalUrl || `/insights/${a.slug}` },
    openGraph: { type: "article", title: a.title, description: a.metaDescription || a.excerpt || undefined, publishedTime: a.publishedAt },
  };
}

export default async function ArticlePage(props: { params: Promise<{ slug: string }> }) {
  const params = await props.params;
  const r = await api<Detail>(`/articles/${params.slug}`);
  if (r.status === "notfound") notFound();
  // Throwing (instead of rendering a notice) lets Next keep serving the last good page and avoids caching an error state.
  if (r.status === "unavailable") throw new Error("content API unavailable");
  const { article: a, related } = r.data;
  const url = a.canonicalUrl || `${site.url}/insights/${a.slug}`;
  const share = encodeURIComponent(url);

  return (
    <article className="mx-auto max-w-3xl px-5 py-16">
      <JsonLd data={{
        "@context": "https://schema.org", "@type": "Article", headline: a.title, description: a.metaDescription || a.excerpt || undefined,
        datePublished: a.publishedAt, dateModified: a.updatedAt, mainEntityOfPage: url,
        author: a.authorName ? { "@type": "Person", name: a.authorName } : { "@type": "Organization", name: site.name },
        publisher: { "@type": "Organization", name: site.name },
      }} />
      <JsonLd data={breadcrumb(site.url, [{ name: "Home", path: "/" }, { name: "Insights", path: "/insights" }, { name: a.title, path: `/insights/${a.slug}` }])} />
      <p className="text-sm"><Link className="text-signal hover:underline" href="/insights">All insights</Link></p>
      <p className="mt-4 text-xs text-mist/60">{a.categoryName && <>{a.categoryName} · </>}{formatDate(a.publishedAt)} · {a.readingMinutes} min read</p>
      <TrackView event="article_view" slug={a.slug} />
      <h1 className="mt-2 font-display text-4xl font-semibold">{a.title}</h1>
      {a.authorName && <p className="mt-3 text-sm text-mist/70">By {a.authorName}{a.authorBio && <span className="block text-mist/60">{a.authorBio}</span>}</p>}
      <div className="mt-8"><Markdown>{a.bodyMd ?? ""}</Markdown></div>
      {a.tags.length > 0 && <p className="mt-8 text-sm text-mist/60">Tags: {a.tags.join(", ")}</p>}
      <p className="mt-6 flex gap-4 text-sm text-mist/70">
        Share:
        <a className="underline" rel="noopener noreferrer" target="_blank" href={`https://www.linkedin.com/sharing/share-offsite/?url=${share}`}>LinkedIn</a>
        <a className="underline" rel="noopener noreferrer" target="_blank" href={`https://twitter.com/intent/tweet?url=${share}&text=${encodeURIComponent(a.title)}`}>X</a>
        <a className="underline" href={`mailto:?subject=${encodeURIComponent(a.title)}&body=${share}`}>Email</a>
      </p>
      {related.length > 0 && (
        <section className="mt-12 border-t border-edge pt-8">
          <h2 className="font-display text-xl font-semibold">Related articles</h2>
          <ul className="mt-3 space-y-2">{related.map((x) => <li key={x.slug}><Link className="text-signal hover:underline" href={`/insights/${x.slug}`}>{x.title}</Link></li>)}</ul>
        </section>
      )}
    </article>
  );
}
