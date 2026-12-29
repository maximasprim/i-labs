export type Slot = { iso: string; time: string };
export type Day = { key: string; label: string; slots: Slot[] };

export function isValidTimeZone(tz: string): boolean {
  if (!tz || tz.length > 64) return false;
  try { new Intl.DateTimeFormat("en", { timeZone: tz }); return true; } catch { return false; }
}

export function detectTimeZone(): string {
  try { const tz = Intl.DateTimeFormat().resolvedOptions().timeZone; return isValidTimeZone(tz) ? tz : "UTC"; } catch { return "UTC"; }
}

export function timeZones(): string[] {
  const list = (Intl as unknown as { supportedValuesOf?: (k: string) => string[] }).supportedValuesOf?.("timeZone") ?? [];
  const base = list.length ? list : ["UTC", "Africa/Nairobi", "Africa/Lagos", "Africa/Johannesburg", "Europe/London", "Europe/Paris", "America/New_York", "America/Los_Angeles", "Asia/Dubai", "Asia/Kolkata", "Asia/Singapore", "Australia/Sydney"];
  const own = detectTimeZone();
  return base.includes(own) ? base : [own, ...base];
}

const part = (d: Date, tz: string, opts: Intl.DateTimeFormatOptions) => new Intl.DateTimeFormat("en-GB", { timeZone: tz, ...opts }).format(d);

/** "09:00" in the given zone. */
export const timeIn = (iso: string, tz: string) => part(new Date(iso), tz, { hour: "2-digit", minute: "2-digit", hourCycle: "h23" });

/** "Monday 19 October 2026, 09:00" in the given zone. Assembled from parts so the wording never depends on a browser's locale punctuation. */
export function fullIn(iso: string, tz: string): string {
  const parts = new Intl.DateTimeFormat("en-GB", { timeZone: tz, weekday: "long", day: "numeric", month: "long", year: "numeric" }).formatToParts(new Date(iso));
  const get = (t: string) => parts.find((p) => p.type === t)?.value ?? "";
  return `${get("weekday")} ${get("day")} ${get("month")} ${get("year")}, ${timeIn(iso, tz)}`;
}

/** Groups UTC slot times by the calendar day they fall on in the chosen zone, so a visitor sees their own days and hours. */
export function groupSlots(isos: string[], tz: string): Day[] {
  const days = new Map<string, Day>();
  for (const iso of [...isos].sort()) {
    const d = new Date(iso);
    const key = new Intl.DateTimeFormat("en-CA", { timeZone: tz, year: "numeric", month: "2-digit", day: "2-digit" }).format(d);
    if (!days.has(key)) days.set(key, { key, label: part(d, tz, { weekday: "short", day: "numeric", month: "short" }), slots: [] });
    days.get(key)!.slots.push({ iso, time: timeIn(iso, tz) });
  }
  return [...days.values()];
}
