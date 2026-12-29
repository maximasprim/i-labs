import type { Metadata } from "next";
import { adminFetch } from "@/lib/admin/api";
import { Forbidden, Unavailable } from "@/components/admin/ui";

export const metadata: Metadata = { title: "Business report" };
export const dynamic = "force-dynamic";

const columns = [["month", "Month"], ["inquiries", "Inquiries"], ["consultations", "Consultations"], ["registrations", "Course registrations"], ["invoicedKes", "Invoiced (KES)"], ["receivedKes", "Received (KES)"]] as const;
type Report = { months: Record<(typeof columns)[number][0], string | number>[]; outstandingKes: number; overdueKes: number };

export default async function Business() {
  const r = await adminFetch<Report>("/reports/business");
  if (r.status === "forbidden") return <Forbidden />;
  if (r.status !== "ok") return <Unavailable />;
  const { months, outstandingKes, overdueKes } = r.data;
  const rows = [...months].reverse();
  const csv = [columns.map(([, l]) => l), ...rows.map((m) => columns.map(([k]) => m[k]))].map((l) => l.join(",")).join("\n");
  return (
    <div>
      <h1 className="font-display text-3xl font-semibold">Business report</h1>
      <p className="mt-2 text-sm">Unpaid invoices: KES {outstandingKes.toLocaleString("en-KE")}, of which overdue: KES {overdueKes.toLocaleString("en-KE")}.</p>
      <p className="mt-2 text-sm"><a className="underline" download="primus-business-report.csv" href={`data:text/csv;charset=utf-8,${encodeURIComponent(csv)}`}>Download as a spreadsheet (CSV)</a></p>
      <div className="mt-4 overflow-x-auto" tabIndex={0} role="region" aria-label="Last 12 months">
        <table className="w-full text-sm">
          <thead><tr>{columns.map(([k, l]) => <th key={k} scope="col" className="border-b border-edge p-2 text-left">{l}</th>)}</tr></thead>
          <tbody>{rows.map((m) => <tr key={m.month}>{columns.map(([k]) => <td key={k} className="border-b border-edge p-2">{typeof m[k] === "number" ? m[k].toLocaleString("en-KE") : m[k]}</td>)}</tr>)}</tbody>
        </table>
      </div>
      <p className="mt-3 text-xs text-mist/70">Nairobi calendar months. Received includes online payments and invoices marked paid by hand. Refunded payments are left out of the month they were paid.</p>
    </div>
  );
}
