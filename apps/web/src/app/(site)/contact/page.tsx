import type { Metadata } from "next";
import { InquiryForm } from "@/components/InquiryForm";
import { JsonLd } from "@/components/JsonLd";
import { faqPage } from "@/lib/jsonld";
import { getCompany, getGeneralFaqs, getLeadOptions, getServices } from "@/lib/siteContent";
import { socialLinks } from "@/lib/company";

export const metadata: Metadata = {
  title: "Contact",
  description: "Get in touch with PriMus Solutions about software, AI, security or cloud work, or ask a question before you start a project.",
  alternates: { canonical: "/contact" },
};

export default async function Contact() {
  const [services, faqs, company, options] = await Promise.all([getServices(), getGeneralFaqs(), getCompany(), getLeadOptions()]);
  const socials = socialLinks(company);
  return (
    <section className="mx-auto max-w-3xl px-5 py-16">
      <h1 className="font-display text-4xl font-semibold">Contact</h1>
      <p className="mb-8 mt-3 text-mist/70">Send us a message and we will reply by your preferred method.</p>
      {(company.email || company.phone || company.address || socials.length > 0) && (
        <ul className="mb-10 space-y-1 text-sm">
          {company.email && <li>Email: <a className="underline" href={`mailto:${company.email}`}>{company.email}</a></li>}
          {company.phone && <li>Phone: {company.phone}</li>}
          {company.address && <li className="whitespace-pre-line">Address: {company.address}</li>}
          {socials.map(([n, u]) => <li key={n}>{n}: <a className="underline" href={u} rel="noopener noreferrer">{u}</a></li>)}
        </ul>
      )}
      <InquiryForm services={services} options={options} />
      {faqs.length > 0 && (
        <section aria-labelledby="faq" className="mt-16">
          <JsonLd data={faqPage(faqs)} />
          <h2 id="faq" className="font-display text-2xl font-semibold">Common questions</h2>
          <div className="mt-4 divide-y divide-edge/60 rounded-xl border border-edge">
            {faqs.map((f) => (
              <details key={f.question} className="px-4 py-3">
                <summary className="cursor-pointer list-none font-medium marker:content-none">{f.question}</summary>
                <p className="mt-2 text-sm text-mist/75">{f.answer}</p>
              </details>
            ))}
          </div>
        </section>
      )}
    </section>
  );
}
