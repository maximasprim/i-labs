import Link from "next/link";
import type { Meta } from "@/lib/types";

export function Pagination({ meta, basePath, params }: { meta: Meta; basePath: string; params: Record<string, string | undefined> }) {
  const pages = Math.max(1, Math.ceil(meta.total / meta.pageSize));
  if (pages <= 1) return null;
  const href = (p: number) => {
    const qs = new URLSearchParams();
    for (const [k, v] of Object.entries(params)) if (v && k !== "page") qs.set(k, v);
    if (p > 1) qs.set("page", String(p));
    return `${basePath}${qs.toString() ? `?${qs}` : ""}`;
  };
  const cls = "rounded-full border border-edge px-4 py-2 text-sm hover:border-signal";
  return (
    <nav aria-label="Pagination" className="mt-10 flex items-center justify-between">
      {meta.page > 1 ? <Link className={cls} href={href(meta.page - 1)} rel="prev">Previous</Link> : <span />}
      <p className="text-sm text-mist/60">Page {meta.page} of {pages}</p>
      {meta.page < pages ? <Link className={cls} href={href(meta.page + 1)} rel="next">Next</Link> : <span />}
    </nav>
  );
}
