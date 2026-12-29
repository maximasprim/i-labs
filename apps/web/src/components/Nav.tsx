import Link from "next/link";
import { site } from "@/config/site";
import { services as defaultServices, type Service } from "@/data/services";
import { industries as defaultIndustries, type Industry } from "@/data/industries";
import { DesktopNav } from "./DesktopNav";
import { ThemeToggle } from "./ThemeToggle";

// The mobile menu keeps one plain link per section (it has no room for panels); the desktop menu opens a panel for Services and Industries.
const links = [
  { href: "/services", label: "Services" },
  { href: "/industries", label: "Industries" },
  { href: "/work", label: "Our work" },
  { href: "/insights", label: "Insights" },
  { href: "/about", label: "About" },
  { href: "/contact", label: "Contact" },
];

export function Wordmark() {
  return (
    <Link href="/" className="flex items-center gap-2 font-display text-lg font-semibold tracking-tight" aria-label={`${site.name} home`}>
      <svg width="26" height="26" viewBox="0 0 26 26" aria-hidden="true">
        <rect x="1" y="1" width="24" height="24" rx="7" fill="#0C1736" stroke="#2DD4F0" strokeWidth="1.5" />
        <path d="M8 19V7h5a3.5 3.5 0 010 7H8" fill="none" stroke="#2DD4F0" strokeWidth="2" strokeLinecap="round" />
        <circle cx="18.5" cy="18.5" r="2" fill="#7B61FF" />
      </svg>
      <span>PriMus <span className="font-normal text-mist/70">Solutions</span></span>
    </Link>
  );
}

export function Nav({ services = defaultServices, industries = defaultIndustries }: { services?: Pick<Service, "slug" | "title">[]; industries?: Pick<Industry, "slug" | "name">[] }) {
  const menus = [
    // { id: "services", label: "Services", allHref: "/services", allLabel: "All services", items: services.map((s) => ({ href: `/services/${s.slug}`, label: s.title })) },
    { id: "industries", label: "Industries", allHref: "/industries", allLabel: "All industries", items: industries.map((i) => ({ href: `/industries/${i.slug}`, label: i.name })) },
  ];
  return (
    <header className="sticky top-0 z-40 border-b border-edge/60 bg-ink/85 backdrop-blur">
      <nav aria-label="Main" className="mx-auto flex max-w-8xl items-center justify-between gap-4 px-2 py-2">
        <Wordmark />
        <div className="flex items-center gap-5">
          <DesktopNav menus={menus} />
          <Link href="/start-a-project" data-track="nav" className="hidden rounded-full bg-signal px-4 py-2 text-sm font-medium text-ink hover:bg-white md:block">Start a project</Link>
          <ThemeToggle />
          <details className="relative md:hidden">
            <summary className="cursor-pointer list-none rounded-md border border-edge px-3 py-2 text-sm">Menu</summary>
            <ul className="absolute right-0 mt-2 w-56 rounded-xl border border-edge bg-navy p-3 text-sm shadow-xl">
              {links.map((l) => (
                <li key={l.href}><Link className="block rounded-md px-3 py-2 hover:bg-edge" href={l.href}>{l.label}</Link></li>
              ))}
              <li><Link href="/start-a-project" data-track="nav-mobile" className="mt-2 block rounded-md bg-signal px-3 py-2 text-center font-medium text-ink">Start a project</Link></li>
            </ul>
          </details>
        </div>
      </nav>
    </header>
  );
}
