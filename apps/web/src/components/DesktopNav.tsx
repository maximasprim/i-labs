"use client";
import Link from "next/link";
import { useEffect, useRef, useState } from "react";

type Item = { href: string; label: string };
type Menu = { id: string; label: string; allHref: string; allLabel: string; items: Item[] };
const plain: Item[] = [{ href: "/work", label: "Our work" }, { href: "/insights", label: "Insights" }, { href: "/about", label: "About" }, { href: "/contact", label: "Contact" }];

/**
 * The desktop menu. Services and Industries open a panel of links (a disclosure: a real button that says whether it is open),
 * so they work with a keyboard, a screen reader and a touch screen as well as a mouse. The links are in the page even while the
 * panel is closed, so search engines still see them. Escape closes the panel and returns to the button; so do clicking elsewhere,
 * tabbing out of it, or choosing a link.
 */
export function DesktopNav({ menus }: { menus: Menu[] }) {
  const [open, setOpen] = useState<string | null>(null);
  const root = useRef<HTMLUListElement>(null);

  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => { if (!root.current?.contains(e.target as Node)) setOpen(null); };
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      const id = open; setOpen(null);
      root.current?.querySelector<HTMLButtonElement>(`button[data-menu="${id}"]`)?.focus();
    };
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey);
    return () => { document.removeEventListener("mousedown", onDown); document.removeEventListener("keydown", onKey); };
  }, [open]);

  return (
    <ul ref={root} className="hidden items-center gap-7 text-sm md:flex"
      onBlur={(e) => { if (open && !e.currentTarget.contains(e.relatedTarget as Node | null) && e.relatedTarget) setOpen(null); }}>
      {menus.map((m) => (
        <li key={m.id} className="relative">
          <button type="button" data-menu={m.id} aria-expanded={open === m.id} aria-controls={`menu-${m.id}`}
            onClick={() => setOpen(open === m.id ? null : m.id)}
            className="flex items-center gap-1 text-mist/80 hover:text-white">
            {m.label}
            <svg width="12" height="12" viewBox="0 0 12 12" aria-hidden="true" className={`transition-transform ${open === m.id ? "rotate-180" : ""}`}><path d="M2 4l4 4 4-4" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" /></svg>
          </button>
          <div id={`menu-${m.id}`} hidden={open !== m.id} className="absolute left-1/2 top-full z-50 mt-3 w-[28rem] -translate-x-1/2 rounded-2xl border border-edge bg-navy p-4 shadow-xl">
            <Link href={m.allHref} onClick={() => setOpen(null)} className="mb-2 block rounded-md px-3 py-2 font-medium text-signal hover:bg-edge/40">{m.allLabel}</Link>
            <ul className="grid grid-cols-2 gap-x-2">
              {m.items.map((i) => (
                <li key={i.href}><Link href={i.href} onClick={() => setOpen(null)} className="block rounded-md px-3 py-2 text-mist/80 hover:bg-edge/40 hover:text-white">{i.label}</Link></li>
              ))}
            </ul>
          </div>
        </li>
      ))}
      {plain.map((l) => <li key={l.href}><Link className="text-mist/80 hover:text-white" href={l.href}>{l.label}</Link></li>)}
    </ul>
  );
}
