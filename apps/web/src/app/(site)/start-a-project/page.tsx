import type { Metadata } from "next";
import { InquiryForm } from "@/components/InquiryForm";
import { getLeadOptions, getServices } from "@/lib/siteContent";

export const metadata: Metadata = { title: "Start a project", description: "Tell us about your project and our team will respond.", alternates: { canonical: "/start-a-project" } };

export default async function StartAProject(props: { searchParams: Promise<{ service?: string }> }) {
  const searchParams = await props.searchParams;
  const [services, options] = await Promise.all([getServices(), getLeadOptions()]);
  return (
    <section className="mx-auto max-w-3xl px-5 py-16">
      <h1 className="font-display text-4xl font-semibold">Start a project</h1>
      <p className="mb-8 mt-3 text-mist/70">Share a few details. We review every inquiry and reply with next steps.</p>
      <InquiryForm defaultService={searchParams.service} services={services} options={options} />
    </section>
  );
}
