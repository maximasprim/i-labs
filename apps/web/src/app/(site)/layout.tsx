import { Nav } from "@/components/Nav";
import { Footer } from "@/components/Footer";
import { AssistantWidget } from "@/components/assistant/AssistantWidget";
import { AnalyticsProvider } from "@/components/analytics/AnalyticsProvider";
import { site } from "@/config/site";
import { getCompany, getIndustries, getLeadOptions, getServices } from "@/lib/siteContent";

// Public site chrome. The admin area lives outside this group and has its own layout.
export default async function SiteLayout({ children }: { children: React.ReactNode }) {
  const [services, industries, company, options] = await Promise.all([getServices(), getIndustries(), getCompany(), getLeadOptions()]);
  return (
    <>
      <a href="#main" className="sr-only focus:not-sr-only focus:absolute focus:left-3 focus:top-3 focus:z-50 focus:rounded focus:bg-signal focus:px-3 focus:py-2 focus:text-ink">Skip to content</a>
      <Nav services={services} industries={industries} />
      <main id="main">{children}</main>
      <Footer services={services} company={company} />
      <AssistantWidget options={options} />
      <AnalyticsProvider config={site.analytics.enabled ? { enabled: true, domain: site.analytics.domain, scriptSrc: site.analytics.scriptSrc } : { enabled: false }} />
    </>
  );
}
