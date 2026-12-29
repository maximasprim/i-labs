"use client";
import { useEffect, useState } from "react";
import { applyTheme, effectiveTheme, type Theme } from "@/lib/theme";

export function ThemeToggle({ className = "" }: { className?: string }) {
  const [theme, setTheme] = useState<Theme | null>(null); // unknown until mounted, so the server and browser render the same thing
  useEffect(() => {
    setTheme(effectiveTheme());
    // With no saved choice the theme follows the system, so keep the button in step if the system setting changes.
    const mq = window.matchMedia?.("(prefers-color-scheme: light)");
    const onChange = () => { if (!document.documentElement.dataset.theme) setTheme(effectiveTheme()); };
    mq?.addEventListener?.("change", onChange);
    return () => mq?.removeEventListener?.("change", onChange);
  }, []);
  const next: Theme = theme === "light" ? "dark" : "light";
  return (
    <button type="button" onClick={() => { if (theme) { applyTheme(next); setTheme(next); } }} disabled={!theme}
      aria-label={theme ? `Switch to ${next} theme` : "Switch colour theme"}
      className={`inline-flex h-9 w-9 items-center justify-center rounded-full border border-edge text-mist/80 hover:border-signal hover:text-white ${className}`}>
      <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        {theme === "light" ? <path d="M21 12.8A9 9 0 1111.2 3a7 7 0 009.8 9.8z" /> : theme === "dark" ? (
          <><circle cx="12" cy="12" r="4" /><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" /></>
        ) : null}
      </svg>
    </button>
  );
}
