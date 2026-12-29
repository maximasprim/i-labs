import type { MilestoneStatus, ProjectStatus, Role } from "./types";

/** A date-only value from the API ("2026-03-31") shown as a date, never shifted by the viewer's time zone. */
export function formatDate(d: string | null | undefined): string {
  if (!d || !/^\d{4}-\d{2}-\d{2}/.test(d)) return "";
  return new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short", year: "numeric", timeZone: "UTC" }).format(new Date(d.slice(0, 10) + "T00:00:00Z"));
}

/** A full timestamp, in the viewer's own time zone. */
export function formatWhen(iso: string | null | undefined): string {
  if (!iso) return "";
  const t = new Date(iso);
  return Number.isNaN(t.getTime()) ? "" : new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short", year: "numeric" }).format(t);
}

export const projectStatusLabel: Record<ProjectStatus, string> = { planning: "Planning", active: "In progress", on_hold: "On hold", completed: "Completed", cancelled: "Cancelled" };
export const milestoneStatusLabel: Record<MilestoneStatus, string> = { upcoming: "Upcoming", in_progress: "In progress", awaiting_approval: "Waiting for your approval", approved: "Approved", done: "Done" };
export const roleLabel: Record<Role, string> = { member: "Member", approver: "Approver" };

/** Staff and clients see the same words, except that "waiting for approval" is addressed to the client in their view. */
export const staffMilestoneLabel: Record<MilestoneStatus, string> = { ...milestoneStatusLabel, awaiting_approval: "Awaiting client approval" };

export function progress(done: number, total: number): number {
  if (!total || total < 0) return 0;
  return Math.max(0, Math.min(100, Math.round((done / total) * 100)));
}

/** Tone for a status badge: colour is never the only signal, the words are always shown too. */
export function tone(status: string): "good" | "attention" | "neutral" | "bad" {
  if (status === "approved" || status === "done" || status === "completed") return "good";
  if (status === "awaiting_approval") return "attention";
  if (status === "cancelled") return "bad";
  return "neutral";
}
