import { tone } from "@/lib/portal/format";

const cls = {
  good: "border-success/60 text-success",
  attention: "border-warn/60 text-warn",
  bad: "border-danger/60 text-danger",
  neutral: "border-edge text-mist/80",
} as const;

/** The status in words, with a colour as a hint only: the meaning is never carried by colour alone. */
export function StatusBadge({ status, label }: { status: string; label: string }) {
  return <span className={`inline-block rounded-full border px-2.5 py-0.5 text-xs font-medium ${cls[tone(status)]}`}>{label}</span>;
}
