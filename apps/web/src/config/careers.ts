// Recruitment is off unless NEXT_PUBLIC_CAREERS_ENABLED=true. Nothing here is invented: roles come only from configuration.
export type Role = { title: string; location?: string; type?: string; summary?: string; applyUrl?: string };

const clean = (v: unknown, max: number) => (typeof v === "string" && v.trim() ? v.trim().slice(0, max) : undefined);

// Only https links are accepted for applying, so a typo or hostile value in the setting cannot create a javascript: link.
const httpsUrl = (v: unknown) => {
  const s = clean(v, 500);
  if (!s) return undefined;
  try { return new URL(s).protocol === "https:" ? s : undefined; } catch { return undefined; }
};

/** Reads the roles setting (a JSON list). Anything malformed is ignored rather than breaking the build or the page. */
export function parseRoles(raw: string | undefined): Role[] {
  if (!raw || !raw.trim()) return [];
  let data: unknown;
  try { data = JSON.parse(raw); } catch { return []; }
  if (!Array.isArray(data)) return [];
  const roles: Role[] = [];
  for (const r of data.slice(0, 50)) {
    if (!r || typeof r !== "object") continue;
    const o = r as Record<string, unknown>;
    const title = clean(o.title, 120);
    if (!title) continue;
    roles.push({ title, location: clean(o.location, 120), type: clean(o.type, 60), summary: clean(o.summary, 600), applyUrl: httpsUrl(o.applyUrl) });
  }
  return roles;
}

export function readCareers(e: Record<string, string | undefined>) {
  return {
    enabled: (e.NEXT_PUBLIC_CAREERS_ENABLED ?? "").trim().toLowerCase() === "true",
    email: clean(e.NEXT_PUBLIC_CAREERS_EMAIL, 200) ?? clean(e.NEXT_PUBLIC_CONTACT_EMAIL, 200),
    roles: parseRoles(e.NEXT_PUBLIC_CAREERS_ROLES),
  };
}
