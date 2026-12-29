// Everything here is configuration. Empty values are hidden in the UI. Nothing is invented.
const env = (v: string | undefined) => (v && v.trim() ? v.trim() : undefined);

import { readCareers } from "./careers";
import { readAnalytics } from "../../analytics.mjs";

export const site = {
  name: env(process.env.NEXT_PUBLIC_SITE_NAME) ?? "PriMus Solutions",
  url: env(process.env.NEXT_PUBLIC_SITE_URL) ?? "http://localhost:3000",
  tagline: "We engineer technology that moves businesses forward.",
  contact: {
    email: env(process.env.NEXT_PUBLIC_CONTACT_EMAIL),
    phone: env(process.env.NEXT_PUBLIC_CONTACT_PHONE),
  },
  social: {
    LinkedIn: env(process.env.NEXT_PUBLIC_SOCIAL_LINKEDIN),
    GitHub: env(process.env.NEXT_PUBLIC_SOCIAL_GITHUB),
    X: env(process.env.NEXT_PUBLIC_SOCIAL_X),
  },
  // Budget ranges are configurable and never presented as quotes.
  budgetRanges: ["Under $5,000", "$5,000 to $15,000", "$15,000 to $50,000", "$50,000 and above", "Not sure yet"],
  timelines: ["As soon as possible", "1 to 3 months", "3 to 6 months", "Flexible"],
  // Privacy-conscious analytics: off unless a provider and domain are configured (see analytics.mjs). Loads only after the visitor consents.
  analytics: readAnalytics({
    NEXT_PUBLIC_ANALYTICS_PROVIDER: process.env.NEXT_PUBLIC_ANALYTICS_PROVIDER,
    NEXT_PUBLIC_ANALYTICS_DOMAIN: process.env.NEXT_PUBLIC_ANALYTICS_DOMAIN,
    NEXT_PUBLIC_ANALYTICS_SRC: process.env.NEXT_PUBLIC_ANALYTICS_SRC,
  }),
  // Recruitment: hidden everywhere (page, footer, sitemap) until NEXT_PUBLIC_CAREERS_ENABLED=true.
  careers: readCareers({
    NEXT_PUBLIC_CAREERS_ENABLED: process.env.NEXT_PUBLIC_CAREERS_ENABLED,
    NEXT_PUBLIC_CAREERS_EMAIL: process.env.NEXT_PUBLIC_CAREERS_EMAIL,
    NEXT_PUBLIC_CONTACT_EMAIL: process.env.NEXT_PUBLIC_CONTACT_EMAIL,
    NEXT_PUBLIC_CAREERS_ROLES: process.env.NEXT_PUBLIC_CAREERS_ROLES,
  }),
  // Trust elements are populated only with verified information.
  trustElements: [] as { label: string; detail: string }[],
} as const;
