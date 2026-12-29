import Link from "next/link";

export function EmptyState({ title, text, filtered, clearHref }: { title: string; text: string; filtered?: boolean; clearHref?: string }) {
  return (
    <div role="status" className="rounded-2xl border border-dashed border-edge p-10 text-center">
      <h2 className="font-display text-xl font-semibold">{filtered ? "Nothing matches those filters" : title}</h2>
      <p className="mx-auto mt-2 max-w-md text-sm text-mist/70">{filtered ? "Try removing a filter or searching for something else." : text}</p>
      {filtered && clearHref && <Link href={clearHref} className="mt-4 inline-block text-sm text-signal hover:underline">Clear filters</Link>}
    </div>
  );
}

export function Unavailable() {
  return (
    <div role="alert" className="rounded-2xl border border-edge bg-navy/60 p-10 text-center">
      <h2 className="font-display text-xl font-semibold">This section is temporarily unavailable</h2>
      <p className="mx-auto mt-2 max-w-md text-sm text-mist/70">We could not load this content right now. Please try again in a few minutes.</p>
    </div>
  );
}
