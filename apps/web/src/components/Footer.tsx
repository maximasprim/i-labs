import Link from "next/link";
import { site } from "@/config/site";
import { services as defaultServices, type Service } from "@/data/services";
import { envCompany, socialLinks, type Company } from "@/lib/company";
import { Wordmark } from "./Nav";
import { CookiePreferences } from "./analytics/CookiePreferences";
import { ConsultLink } from "./ConsultLink";
import { FooterVideo } from "./FooterVideo";

export function Footer({ services = defaultServices, company = envCompany }: { services?: Pick<Service, "slug" | "title">[]; company?: Company }) {
  const socials = socialLinks(company);
  return (
    <footer className="on-video relative isolate overflow-hidden border-t border-edge/60 bg-ink text-mist">
      <FooterVideo />
      <div className="relative">
      <div className="mx-auto grid max-w-7xl gap-10 px-5 py-12 sm:grid-cols-2 lg:grid-cols-4">
        <div>
          <Wordmark />
          <p className="mt-4 max-w-xs text-sm text-mist/70">{site.tagline}</p>
          {company.email && <p className="mt-4 text-sm"><a className="underline" href={`mailto:${company.email}`}>{company.email}</a></p>}
          {company.phone && <p className="text-sm">{company.phone}</p>}
          {company.address && <p className="whitespace-pre-line text-sm text-mist/70">{company.address}</p>}
          {socials.length > 0 && (
            <ul className="mt-4 flex gap-4 text-sm">
              {socials.map(([n, u]) => <li key={n}><a className="underline" href={u} rel="noopener noreferrer">{n}</a></li>)}
            </ul>
          )}
        </div>
        <div>
          <h2 className="font-display text-sm font-semibold">Services</h2>
          <ul className="mt-3 space-y-2 text-sm text-mist/70">
            {services.slice(0, 7).map((s) => <li key={s.slug}><Link className="hover:text-white" href={`/services/${s.slug}`}>{s.title}</Link></li>)}
          </ul>
        </div>
        <div>
          <h2 className="font-display text-sm font-semibold">Company</h2>
          <ul className="mt-3 space-y-2 text-sm text-mist/70">
            <li><Link className="hover:text-white" href="/work">Our work</Link></li>
            <li><Link className="hover:text-white" href="/innovation-lab">Innovation Lab</Link></li>
            <li><Link className="hover:text-white" href="/insights">Insights</Link></li>
            <li><Link className="hover:text-white" href="/about">About</Link></li>
            <li><Link className="hover:text-white" href="/industries">Industries</Link></li>
            <li><Link className="hover:text-white" href="/contact">Contact</Link></li>
            {site.careers.enabled && <li><Link className="hover:text-white" href="/careers">Careers</Link></li>}
            <li><Link className="hover:text-white" href="/#process">How we work</Link></li>
          </ul>
        </div>
        <div>
          <h2 className="font-display text-sm font-semibold">Get started</h2>
          <ul className="mt-3 space-y-2 text-sm text-mist/70">
            <li><Link className="hover:text-white" href="/start-a-project">Start a project</Link></li>
            <li><Link className="hover:text-white" href="/project-builder">Project builder</Link></li>
            <li><ConsultLink className="hover:text-white">Book a consultation</ConsultLink></li>
            <li><Link className="hover:text-white" href="/academy">Academy</Link></li>
            <li><Link className="hover:text-white" href="/portal/login">Client portal</Link></li>
          </ul>
        </div>
      </div>
      <nav aria-label="Legal" className="border-t border-edge/60 px-5 pt-5">
        <ul className="flex flex-wrap justify-center gap-5 text-xs text-mist/60">
          <li><Link className="hover:text-white" href="/privacy">Privacy Policy</Link></li>
          <li><Link className="hover:text-white" href="/terms">Terms of Service</Link></li>
          <li><Link className="hover:text-white" href="/cookies">Cookie Policy</Link></li>
          {site.analytics.enabled && <li><CookiePreferences /></li>}
        </ul>
      </nav>
      <p className="px-5 py-1 text-center text-xs text-mist/40">© {new Date().getFullYear()} {site.name}. All rights reserved.</p>
      </div>
    </footer>
  );
}
