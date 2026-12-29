"use client";
import { reopenConsent } from "@/lib/consent";

export function CookiePreferences() {
  return <button type="button" onClick={reopenConsent} className="hover:text-white">Cookie preferences</button>;
}
