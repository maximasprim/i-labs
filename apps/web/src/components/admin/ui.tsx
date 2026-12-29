import Link from "next/link";

const tone: Record<string, string> = {
  published: "border-success/60 text-success", scheduled: "border-signal text-signal", draft: "border-edge text-mist/70", archived: "border-edge text-mist/70",
  new: "border-signal text-signal", contacted: "border-volt text-volt", qualified: "border-success/60 text-success", proposal: "border-warn/60 text-warn",
  high: "border-danger/60 text-danger", medium: "border-warn/60 text-warn", low: "border-edge text-mist/60",
  won: "border-success/60 text-success", lost: "border-edge text-mist/60", spam: "border-danger/50 text-danger",
};

export function Badge({ value }: { value: string }) {
  return <span className={`rounded-full border px-2 py-0.5 text-xs capitalize ${tone[value] ?? "border-edge text-mist/70"}`}>{value}</span>;
}

export function Forbidden() {
  return (
    <div role="alert" className="rounded-2xl border border-edge bg-navy/60 p-8 text-center">
      <h1 className="font-display text-xl font-semibold">You do not have access to this page</h1>
      <p className="mt-2 text-sm text-mist/70">Your role does not include it. Ask an owner or admin if you need access.</p>
      <Link href="/admin" className="mt-4 inline-block text-sm text-signal hover:underline">Back to the dashboard</Link>
    </div>
  );
}

export function Unavailable() {
  return (
    <div role="alert" className="rounded-2xl border border-edge bg-navy/60 p-8 text-center">
      <h1 className="font-display text-xl font-semibold">This page is temporarily unavailable</h1>
      <p className="mt-2 text-sm text-mist/70">The service did not respond. Try again in a moment.</p>
    </div>
  );
}

export const inputCls = "mt-1 w-full rounded-lg border border-edge bg-navy px-3 py-2 text-sm text-white placeholder:text-mist/70";
