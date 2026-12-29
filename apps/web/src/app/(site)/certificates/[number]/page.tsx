import type { Metadata } from "next";
import { notFound } from "next/navigation";

export const metadata: Metadata = { title: "Certificate", robots: { index: false } };
export const dynamic = "force-dynamic";

type Certificate = { number: string; fullName: string; course: string; approver: string; issuedAt: string; revoked: boolean };

export default async function CertificatePage(props: { params: Promise<{ number: string }> }) {
  const { number } = await props.params;
  if (!/^PM-CERT-[0-9A-Fa-f]{16}$/.test(number)) notFound();
  const res = await fetch(`${process.env.API_BASE_URL ?? "http://localhost:8080"}/api/v1/certificates/${number}`, { cache: "no-store", signal: AbortSignal.timeout(8000) });
  if (res.status === 404) notFound();
  if (!res.ok) throw new Error("certificate unavailable");
  const c: Certificate = (await res.json()).data;
  return (
    <div className="mx-auto max-w-3xl px-5 py-16">
      <div className="rounded-3xl border-2 border-signal p-10 text-center">
        {c.revoked && <p role="alert" className="mb-6 text-danger">This certificate has been revoked and is not valid.</p>}
        <p>PriMus Solutions Technology Academy</p>
        <h1 className="mt-4 font-display text-3xl font-semibold">Certificate of completion</h1>
        <p className="mt-8 font-display text-2xl">{c.fullName}</p>
        <p className="mt-3">completed the course</p>
        <p className="mt-2 font-display text-xl font-semibold">{c.course}</p>
        <p className="mt-8 text-sm">Approved by {c.approver}, CEO, on {new Intl.DateTimeFormat("en-GB", { dateStyle: "long", timeZone: "Africa/Nairobi" }).format(new Date(c.issuedAt))}</p>
        <p className="mt-2 text-xs text-mist/70">Certificate number {c.number}</p>
      </div>
    </div>
  );
}
