"use client";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useState } from "react";

export type NavGroup = { title: string; items: { href: string; label: string; icon: string }[] };

const icons: Record<string, string> = {
  home: "M3 11l9-7 9 7v9H3zM9 20v-6h6v6", users: "M16 20v-2a4 4 0 00-8 0v2M12 11a3 3 0 100-6 3 3 0 000 6z", calendar: "M4 6h16v14H4zM4 10h16M9 3v4M15 3v4",
  chat: "M4 5h16v11H9l-5 4z", chart: "M4 20V10M10 20V4M16 20v-7M22 20H2", star: "M12 4l2.4 5 5.6.7-4 3.9 1 5.4-5-2.7-5 2.7 1-5.4-4-3.9 5.6-.7z",
  clock: "M12 3a9 9 0 100 18 9 9 0 000-18zM12 7v5l3 2", briefcase: "M3 8h18v12H3zM9 8V4h6v4", card: "M3 6h18v12H3zM3 10h18", book: "M5 4h14v16H5zM9 4v16",
  file: "M6 3h9l4 4v14H6zM14 3v5h5", grid: "M4 4h7v7H4zM13 4h7v7h-7zM4 13h7v7H4zM13 13h7v7h-7z", image: "M4 5h16v14H4zM4 16l5-5 4 4 2-2 5 5",
  help: "M12 3a9 9 0 100 18 9 9 0 000-18zM9.5 9.5a2.5 2.5 0 115 0c0 2-2.5 2-2.5 4M12 17h.01", gear: "M12 9a3 3 0 100 6 3 3 0 000-6zM12 2v3M12 19v3M2 12h3M19 12h3M5 5l2 2M17 17l2 2M5 19l2-2M17 7l2-2",
};
const Icon = ({ name }: { name: string }) => (
  <svg aria-hidden="true" viewBox="0 0 24 24" className="h-4 w-4 shrink-0 fill-none stroke-current" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round"><path d={icons[name] ?? icons.file} /></svg>
);

export function AdminShell({ groups, name, role, canSearch, children }: { groups: NavGroup[]; name: string; role: string; canSearch: boolean; children: React.ReactNode }) {
  const path = usePathname() ?? "/admin";
  const [open, setOpen] = useState(false);
  const active = (href: string) => (href === "/admin" ? path === href : path === href || path.startsWith(`${href}/`));
  const current = groups.flatMap((g) => g.items).find((i) => i.href !== "/admin" && active(i.href))?.label ?? "Overview";
  return (
    <div className="min-h-screen lg:flex">
      <aside id="admin-side" className={`${open ? "flex" : "hidden"} fixed inset-y-0 left-0 z-40 w-52 flex-col border-r border-edge/60 bg-ink lg:sticky lg:top-0 lg:flex lg:h-screen`}>
        <Link href="/admin" onClick={() => setOpen(false)} className="flex items-center gap-2 px-5 py-4 font-display font-semibold">
          <span aria-hidden="true" className="grid h-7 w-7 place-items-center rounded-lg bg-signal text-sm font-bold text-ink">P</span>PriMus Admin
        </Link>
        <nav aria-label="Admin" className="flex-1 overflow-y-auto px-3 pb-4">
          {groups.map((g) => (
            <div key={g.title || "top"} className="mt-2">
              {g.title && <p className="px-2 pb-1 pt-3 text-xs text-mist/60">{g.title}</p>}
              <ul>
                {g.items.map((i) => (
                  <li key={i.href}>
                    <Link href={i.href} onClick={() => setOpen(false)} aria-current={active(i.href) ? "page" : undefined}
                      className={`flex items-center gap-3 rounded-lg px-2 py-1.5 text-sm transition-all duration-200 hover:translate-x-1 hover:bg-edge/60 ${active(i.href) ? "bg-edge font-medium text-mist shadow-[inset_3px_0_0_rgb(var(--c-signal))]" : "text-mist/70"}`}>
                      <Icon name={i.icon} />{i.label}
                    </Link>
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </nav>
        <div className="m-3 flex items-center gap-3 rounded-xl border border-edge bg-navy/60 p-3">
          <span aria-hidden="true" className="grid h-9 w-9 shrink-0 place-items-center rounded-full bg-volt text-sm font-semibold text-white">{name.slice(0, 1).toUpperCase()}</span>
          <div className="min-w-0 text-xs">
            <p className="truncate font-medium">{name}</p>
            <p className="text-mist/60">{role}</p>
            <form action="/api/admin/logout" method="post"><button className="text-signal underline">Sign out</button></form>
          </div>
        </div>
      </aside>
      {open && <button type="button" aria-label="Close menu" onClick={() => setOpen(false)} className="fixed inset-0 z-30 bg-black/60 lg:hidden" />}
      <div className="min-w-0 flex-1">
        <header className="sticky top-0 z-20 flex flex-wrap items-center gap-3 border-b border-edge/60 bg-ink/85 px-5 py-3 backdrop-blur">
          <button type="button" aria-expanded={open} aria-controls="admin-side" onClick={() => setOpen(!open)} className="rounded-lg border border-edge px-3 py-1.5 text-sm lg:hidden">Menu</button>
          <p className="text-sm text-mist/60">Admin <span aria-hidden="true">/</span> <span className="text-mist">{current}</span></p>
          <div className="ml-auto flex items-center gap-3">
            {canSearch && (
              <form action="/admin/leads" method="get" role="search" aria-label="Quick lead search" className="hidden sm:block">
                <input name="q" maxLength={100} aria-label="Search leads" placeholder="Search leads" className="w-56 rounded-lg border border-edge bg-navy/60 px-3 py-1.5 text-sm transition-all focus:w-72" />
              </form>
            )}
            <a href="/" target="_blank" rel="noreferrer" className="rounded-lg bg-signal px-4 py-1.5 text-sm font-medium text-ink transition hover:shadow-[0_0_20px_rgb(45_212_240/0.5)]">View website</a>
          </div>
        </header>
        <main className="mx-auto max-w-8xl px-2 py-2">{children}</main>
      </div>
    </div>
  );
}
