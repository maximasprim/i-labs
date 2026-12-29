import type { Metadata } from "next";
import { LegalPage } from "@/components/LegalPage";
import { site } from "@/config/site";
import { getCompany } from "@/lib/siteContent";

export const metadata: Metadata = { title: "Terms of Service", alternates: { canonical: "/terms" } };

export default async function Terms() {
  const company = await getCompany();
  return (
    <LegalPage title="Terms of Service" updated="October 2026">
      <h2>Using this website</h2>
      <p>By using this website you agree to these terms. If you do not agree, please do not use the site.</p>
      <h2>Information on the site</h2>
      <p>Content here is general information about {site.name} services. It is not a quote, offer or contract. Scope, timelines and prices are agreed in writing with our team before any work starts.</p>
      <h2>AI-generated content</h2>
      <p>Where the site offers AI-assisted features, their output is labelled as AI-generated and preliminary. It may contain errors and should be confirmed with our team.</p>
      <h2>Acceptable use</h2>
      <ul>
        <li>Do not attempt to disrupt, probe or gain unauthorized access to the site or its systems.</li>
        <li>Do not submit unlawful content or content you have no right to share.</li>
        <li>Do not use automated means to submit forms or scrape the site at scale.</li>
      </ul>
      <h2>Intellectual property</h2>
      <p>The site design, text and branding belong to {site.name} unless stated otherwise. Project work is governed by the agreement signed for that project.</p>
      <h2>Liability</h2>
      <p>[Limitation of liability and governing law to be completed by {site.name} with legal advice.]</p>
      <h2>Contact</h2>
      <p>{company.email ? `Questions about these terms: ${company.email}.` : "Contact details to be completed."}</p>
    </LegalPage>
  );
}
