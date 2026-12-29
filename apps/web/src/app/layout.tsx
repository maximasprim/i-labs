import type { Metadata } from "next";
import "./globals.css";
import { site } from "@/config/site";
import { themeInitScript } from "@/lib/theme";
import { JsonLd } from "@/components/JsonLd";
import { getCompany } from "@/lib/siteContent";
import { socialLinks } from "@/lib/company";

export const metadata: Metadata = {
  metadataBase: new URL(site.url),
  title: { default: `${site.name} | Software, AI and digital engineering`, template: `%s | ${site.name}` },
  description: "Software engineering, AI, cloud and cybersecurity services that take you from idea to a deployed, secured and maintained solution.",
  openGraph: { siteName: site.name, type: "website" },
};

export default async function RootLayout({ children }: { children: React.ReactNode }) {
  const company = await getCompany(); // cached with the rest of the site content, so this is not a request per page view
  return (
    <html lang="en" suppressHydrationWarning>
      <head>
        <script dangerouslySetInnerHTML={{ __html: themeInitScript }} />
      </head>
      <body>
        <JsonLd data={[
          { "@context": "https://schema.org", "@type": "Organization", name: site.name, url: site.url, ...(company.email ? { email: company.email } : {}), ...(company.phone ? { telephone: company.phone } : {}), ...(company.address ? { address: { "@type": "PostalAddress", streetAddress: company.address.replace(/\n/g, ", ") } } : {}), sameAs: socialLinks(company).map(([, u]) => u) },
          { "@context": "https://schema.org", "@type": "WebSite", name: site.name, url: site.url },
        ]} />
        {children}
      </body>
    </html>
  );
}
