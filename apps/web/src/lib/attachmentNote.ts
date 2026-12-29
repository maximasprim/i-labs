import type { ApiResult } from "./api";
import { parseUploadConfig } from "./uploads";

export type AttachmentState = { kind: "off" } | { kind: "on"; hours: number } | { kind: "unknown" };

/** Whether the project form offers attachments right now. "unknown" when the API could not be asked. */
export function attachmentState(r: ApiResult<unknown>): AttachmentState {
  if (r.status !== "ok") return { kind: "unknown" };
  const cfg = parseUploadConfig({ data: r.data });
  return cfg ? { kind: "on", hours: cfg.pendingHours } : { kind: "off" };
}

/**
 * What the Privacy Policy says about attached files, or null when attachments are off (so the policy says nothing about a feature
 * that does not exist). It states only what the platform really does; periods the company must decide are left as marked blanks.
 */
export function attachmentNote(state: AttachmentState, company: string): string | null {
  if (state.kind === "off") return null;
  const wait = state.kind === "on" ? `within ${state.hours} ${state.hours === 1 ? "hour" : "hours"}` : "within a short time";
  return (
    `Where the project form offers file attachments, a file you choose is uploaded straight away and stored privately. If you do not send the form ${wait}, it is deleted automatically. ` +
    `A file you send with an inquiry is kept with that inquiry. Only authorized ${company} personnel can open it, and each time one is opened it is recorded. ` +
    "Please attach only what helps us understand your project. You can ask us to delete a file at any time using the details above; deleted files may remain in our backups for [backup period to be set by the company] before they are overwritten."
  );
}
