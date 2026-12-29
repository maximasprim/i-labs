export type Window = { start: string; end: string };
export type AvailabilityConfig = {
  enabled: boolean; timezone: string; weekly: Record<string, Window[]>; slotMinutes: number; minNoticeHours: number; maxDaysAhead: number; maxPerDay: number; blackoutDates: string[];
};
export const DAYS: [string, string][] = [["mon", "Monday"], ["tue", "Tuesday"], ["wed", "Wednesday"], ["thu", "Thursday"], ["fri", "Friday"], ["sat", "Saturday"], ["sun", "Sunday"]];

export const windowsToText = (ws: Window[] | undefined) => (ws ?? []).map((w) => `${w.start}-${w.end}`).join(", ");

const pad = (t: string) => (t.length === 4 ? `0${t}` : t);

/** "09:00-12:30, 14:00-17:00" -> windows. An empty string means a day off. */
export function parseWindows(text: string): { ok: true; windows: Window[] } | { ok: false; error: string } {
  const parts = text.split(",").map((p) => p.trim()).filter(Boolean);
  const windows: Window[] = [];
  for (const p of parts) {
    const m = /^(\d{1,2}:\d{2})\s*(?:-|–|to)\s*(\d{1,2}:\d{2})$/.exec(p);
    if (!m) return { ok: false, error: `"${p}" is not a time range like 09:00-12:30` };
    windows.push({ start: pad(m[1]), end: pad(m[2]) });
  }
  return { ok: true, windows };
}

/** One date per line or separated by commas, like 2026-12-25. */
export const parseDates = (text: string) => text.split(/[\s,]+/).map((d) => d.trim()).filter(Boolean);

export type AvailabilityForm = {
  enabled: boolean; timezone: string; slotMinutes: string; minNoticeHours: string; maxDaysAhead: string; maxPerDay: string; blackout: string; days: Record<string, string>;
};

export function configToForm(c: AvailabilityConfig): AvailabilityForm {
  return {
    enabled: c.enabled, timezone: c.timezone, slotMinutes: String(c.slotMinutes), minNoticeHours: String(c.minNoticeHours), maxDaysAhead: String(c.maxDaysAhead),
    maxPerDay: String(c.maxPerDay), blackout: c.blackoutDates.join("\n"), days: Object.fromEntries(DAYS.map(([k]) => [k, windowsToText(c.weekly[k])])),
  };
}

export function formToConfig(f: AvailabilityForm): { ok: true; config: AvailabilityConfig } | { ok: false; error: string; field: string } {
  const weekly: Record<string, Window[]> = {};
  for (const [k, label] of DAYS) {
    const r = parseWindows(f.days[k] ?? "");
    if (!r.ok) return { ok: false, error: `${label}: ${r.error}`, field: `day-${k}` };
    if (r.windows.length) weekly[k] = r.windows;
  }
  return {
    ok: true,
    config: { enabled: f.enabled, timezone: f.timezone.trim(), weekly, slotMinutes: Number(f.slotMinutes), minNoticeHours: Number(f.minNoticeHours), maxDaysAhead: Number(f.maxDaysAhead), maxPerDay: Number(f.maxPerDay), blackoutDates: parseDates(f.blackout) },
  };
}
