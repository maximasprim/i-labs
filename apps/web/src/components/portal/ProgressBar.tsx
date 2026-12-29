import { progress } from "@/lib/portal/format";

export function ProgressBar({ done, total }: { done: number; total: number }) {
  const pct = progress(done, total);
  const label = total === 0 ? "No milestones yet" : `${done} of ${total} milestone${total === 1 ? "" : "s"} complete`;
  return (
    <div>
      <div role="progressbar" aria-label="Project progress" aria-valuemin={0} aria-valuemax={100} aria-valuenow={pct} aria-valuetext={label} className="h-2 w-full overflow-hidden rounded-full bg-edge/60">
        <div className="h-full rounded-full bg-signal" style={{ width: `${pct}%` }} />
      </div>
      <p className="mt-1 text-xs text-mist/70">{label}</p>
    </div>
  );
}
