import { site } from "@/config/site";

// The company's contact details as the website shows them. Staff set them in the admin area (Settings); the deployment settings
// (NEXT_PUBLIC_CONTACT_EMAIL and so on) are the fallback for anything staff have not filled in. Empty means "not shown".
export type Company = { email?: string; phone?: string; address?: string; social: { LinkedIn?: string; GitHub?: string; X?: string } };

export type ApiCompany = { email?: string; phone?: string; address?: string; social?: { linkedin?: string; github?: string; x?: string } };

export const envCompany: Company = { email: site.contact.email, phone: site.contact.phone, address: undefined, social: { ...site.social } };

const text = (v: unknown, max: number) => (typeof v === "string" && v.trim() ? v.trim().slice(0, max) : undefined);

// The API already checks every value. These checks repeat the ones that matter for safety, so a link or address from any source
// can never turn into a script link or a broken mailto: on a page.
const email = (v: unknown) => { const s = text(v, 200); return s && /^[^\s@<>"',;:\\]+@[^\s@<>"',;:\\]+\.[^\s@<>"',;:\\]+$/.test(s) ? s : undefined; };
const https = (v: unknown) => { const s = text(v, 300); if (!s) return undefined; try { const u = new URL(s); return u.protocol === "https:" && !u.username && !u.password ? s : undefined; } catch { return undefined; } };

/** What staff saved wins, field by field; anything they left empty (or that fails the safety checks) falls back to the deployment setting. */
export function mergeCompany(fallback: Company, saved?: ApiCompany | null): Company {
  if (!saved || typeof saved !== "object") return fallback;
  const s = saved.social ?? {};
  return {
    email: email(saved.email) ?? fallback.email,
    phone: text(saved.phone, 40) ?? fallback.phone,
    address: text(saved.address, 300) ?? fallback.address,
    social: { LinkedIn: https(s.linkedin) ?? fallback.social.LinkedIn, GitHub: https(s.github) ?? fallback.social.GitHub, X: https(s.x) ?? fallback.social.X },
  };
}

export const socialLinks = (c: Company) => Object.entries(c.social).filter(([, v]) => v) as [string, string][];
