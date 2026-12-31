"use client";
import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";

/** The header bar: see-through over the home page video, solid once the visitor scrolls and on every other page. */
export function NavShell({ children }: { children: React.ReactNode }) {
  const home = usePathname() === "/";
  const [scrolled, setScrolled] = useState(false);
  useEffect(() => {
    const onScroll = () => setScrolled(window.scrollY > 24);
    onScroll();
    window.addEventListener("scroll", onScroll, { passive: true });
    return () => window.removeEventListener("scroll", onScroll);
  }, []);
  const clear = home && !scrolled;
  return (
    <header className={`sticky top-0 z-40 border-b transition-colors duration-300 ${clear ? "on-video border-transparent bg-transparent text-mist" : "border-edge/60 bg-ink/85 backdrop-blur"}`}>
      {children}
    </header>
  );
}
