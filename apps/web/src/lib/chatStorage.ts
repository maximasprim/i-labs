import { site } from "@/config/site";
import type { ApiResult } from "./api";

export type AssistantStatus = { enabled: boolean; retentionDays?: number };

/** Turns the API answer into days: null when we could not find out, 0 when chats are not saved. */
export function daysFromStatus(r: ApiResult<AssistantStatus>): number | null {
  if (r.status !== "ok") return null;
  const d = r.data.retentionDays;
  return r.data.enabled && Number.isInteger(d) && (d as number) > 0 ? (d as number) : 0;
}

/** What the Privacy Policy says about assistant chats. days: null = unknown, 0 = not saved, above 0 = saved for that many days. */
export function chatStorageNote(days: number | null): string {
  if (days === null) return "Depending on how the site is configured, conversations with the assistant may be saved for a limited time so our team can review them. The chat window tells you when this is the case.";
  if (days > 0) return `Conversations with the assistant are saved in our database for ${days} ${days === 1 ? "day" : "days"} so our team can review them and follow up, and are then deleted automatically. Email addresses, web links and phone numbers are removed before saving. Only authorized ${site.name} personnel can read them, and each time one is opened it is logged. You can ask us to delete a conversation sooner.`;
  return "Conversations are kept in memory for a short time so the assistant can follow the discussion, then discarded. We do not store them in our database.";
}
