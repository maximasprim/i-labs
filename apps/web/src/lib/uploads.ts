// Shared helpers for the file picker on the inquiry form. The API makes the real decisions (it checks every file by its
// content); these only let the page explain a problem before a file is sent, and describe the limits to the visitor.

export type UploadConfig = { enabled: true; maxBytes: number; maxFiles: number; accept: string[]; pendingHours: number };

/** Reads the settings the API reports. Anything unexpected means "attachments off", so the form still works without them. */
export function parseUploadConfig(json: unknown): UploadConfig | null {
  const d = (json as { data?: Record<string, unknown> } | null)?.data;
  if (!d || d.enabled !== true) return null;
  const { maxBytes, maxFiles, accept, pendingHours } = d;
  const okInt = (n: unknown, lo: number, hi: number): n is number => typeof n === "number" && Number.isInteger(n) && n >= lo && n <= hi;
  if (!okInt(maxBytes, 1, 64 << 20) || !okInt(maxFiles, 1, 10) || !okInt(pendingHours, 1, 24 * 14)) return null;
  if (!Array.isArray(accept) || accept.length === 0 || accept.length > 20) return null;
  const exts = accept.flatMap((a) => (typeof a === "string" ? a.split(",") : [])).filter((e) => /^\.[a-z0-9]{2,5}$/.test(e));
  if (exts.length === 0) return null;
  return { enabled: true, maxBytes, maxFiles, accept: exts, pendingHours };
}

export function formatBytes(n: number): string {
  if (n < 1024) return n === 1 ? "1 byte" : `${n} bytes`;
  if (n < 1024 * 1024) return `${Math.max(1, Math.round(n / 1024))} KB`;
  const mb = n / (1024 * 1024);
  return `${mb >= 10 ? Math.round(mb) : Math.round(mb * 10) / 10} MB`;
}

export const extensionOf = (name: string): string => {
  const i = name.lastIndexOf(".");
  return i > 0 ? name.slice(i).toLowerCase() : "";
};

/** A quick check before sending. Returns what is wrong in words a visitor can act on, or null if the file looks fine. */
export function checkFile(file: { name: string; size: number }, cfg: UploadConfig): string | null {
  if (file.size === 0) return "That file is empty.";
  if (file.size > cfg.maxBytes) return `That file is larger than ${formatBytes(cfg.maxBytes)}.`;
  if (!cfg.accept.includes(extensionOf(file.name))) return "That type of file cannot be attached. Use PDF, PNG, JPEG, Word, Excel or text.";
  return null;
}

/** The error text for a failed upload response, kept free of anything technical. */
export function uploadErrorMessage(status: number, json: unknown): string {
  const msg = (json as { error?: { message?: unknown } } | null)?.error?.message;
  if (typeof msg === "string" && msg.length > 0 && msg.length < 200 && [413, 422, 429, 503].includes(status)) return msg;
  if (status === 429) return "You are sending files too quickly. Please wait a minute and try again.";
  return "We could not attach that file. Please try again, or send your inquiry without it.";
}
