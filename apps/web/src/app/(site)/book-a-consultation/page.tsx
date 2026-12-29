import type { Metadata } from "next";
import { ConsultationBooker } from "@/components/ConsultationBooker";

export const metadata: Metadata = {
  title: "Book a consultation",
  description: "Choose a time to talk to the PriMus Solutions team about your project.",
  alternates: { canonical: "/book-a-consultation" },
};

export default function BookAConsultation() {
  return (
    <section className="mx-auto max-w-3xl px-5 py-16">
      <h1 className="font-display text-4xl font-semibold">Book a consultation</h1>
      <p className="mb-10 mt-3 max-w-xl text-mist/70">Pick a time that suits you. We hold it for you and confirm by email with the meeting details.</p>
      <ConsultationBooker />
    </section>
  );
}
