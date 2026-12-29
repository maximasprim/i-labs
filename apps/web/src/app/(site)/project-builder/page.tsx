import { getLeadOptions } from "@/lib/siteContent";
import type { Metadata } from "next";
import { ProjectBuilder } from "@/components/ProjectBuilder";

export const metadata: Metadata = {
  title: "Project builder",
  description: "Describe what you want to build and get a structured requirements brief to share with our team.",
  alternates: { canonical: "/project-builder" },
};

export default async function ProjectBuilderPage() {
  const options = await getLeadOptions();
  return (
    <section className="mx-auto max-w-3xl px-5 py-16">
      <h1 className="font-display text-4xl font-semibold">Project builder</h1>
      <p className="mb-10 mt-3 max-w-xl text-mist/70">Answer a few questions and we will generate a structured brief. You can submit it for review or ask for a consultation.</p>
      <ProjectBuilder options={options} />
    </section>
  );
}
