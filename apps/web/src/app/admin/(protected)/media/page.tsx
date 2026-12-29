import type { Metadata } from "next";
import { adminFetch } from "@/lib/admin/api";
import { api } from "@/lib/api";
import { Forbidden } from "@/components/admin/ui";
import { MediaLibrary } from "@/components/admin/MediaLibrary";
import { Pagination } from "@/components/Pagination";
import { parseUploadConfig } from "@/lib/uploads";
import type { MediaItem } from "@/lib/admin/media";

export const metadata: Metadata = { title: "Picture library" };
export const dynamic = "force-dynamic";

export default async function Media(props: { searchParams: Promise<{ q?: string; page?: string }> }) {
  const searchParams = await props.searchParams;
  const q = (searchParams.q ?? "").slice(0, 100);
  const [r, cfg] = await Promise.all([adminFetch<MediaItem[]>("/media", { q: q || undefined, page: searchParams.page, pageSize: "24" }), api<unknown>("/uploads/config")]);
  if (r.status === "forbidden") return <Forbidden />;
  const maxBytes = (cfg.status === "ok" ? parseUploadConfig({ data: cfg.data })?.maxBytes : undefined) ?? 4 * 1024 * 1024;
  return (
    <>
      <h1 className="font-display text-3xl font-semibold">Picture library</h1>
      <p className="mt-3 max-w-2xl text-sm text-mist/80">Pictures for articles, portfolio projects, products and logos. Add a picture here, then use it from the editors with the "Add from the picture library" button, or copy what to paste.</p>
      {r.status !== "ok" ? (
        <p role="alert" className="mt-8 rounded-2xl border border-edge p-6 text-sm">
          The picture library is not available. It needs file storage to be set up on the server (the <code>STORAGE_BACKEND</code> setting, see the deployment guide), or the service cannot be reached right now.
        </p>
      ) : (
        <div className="mt-6">
          <form method="get" role="search" className="mb-6 flex flex-wrap items-end gap-3">
            <div className="text-sm"><label htmlFor="q">Search pictures</label><input id="q" name="q" defaultValue={q} maxLength={100} className="mt-1 block rounded-lg border border-edge bg-ink px-3 py-2" /></div>
            <button className="rounded-full bg-signal px-5 py-2 text-sm font-medium text-ink hover:bg-white">Search</button>
          </form>
          <MediaLibrary items={r.data} maxBytes={maxBytes} />
          {r.meta && <Pagination meta={r.meta} basePath="/admin/media" params={{ q: q || undefined, page: searchParams.page }} />}
        </div>
      )}
    </>
  );
}
