"use client";
import { useState } from "react";
import { portalSend } from "@/lib/portal/request";

export type Invoice = { id: string; number: string; description: string; amountKes: number; dueOn: string; status: string };

export function Invoices({ invoices, projectId }: { invoices: Invoice[]; projectId: string }) {
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const shown = invoices.filter((i) => i.status !== "void");
  return (
    <section aria-labelledby="inv-h" className="mt-12">
      <h2 id="inv-h" className="font-display text-2xl font-semibold">Invoices</h2>
      {shown.length === 0 && <p className="mt-4 text-mist/75">No invoices yet.</p>}
      {note && <p role="status" className="mt-3 text-sm">{note}</p>}
      <ul className="mt-4 space-y-3">
        {shown.map((i) => (
          <li key={i.id} className="rounded-2xl border border-edge p-5">
            <p className="font-semibold">{i.number}: KES {i.amountKes.toLocaleString("en-KE")}</p>
            <p className="text-sm">{i.description}</p>
            <p className="text-xs text-mist/70">{i.status === "paid" ? "Paid" : `Due ${i.dueOn}`}</p>
            {i.status === "open" && <form className="mt-3 flex flex-wrap items-end gap-3 text-sm" onSubmit={async (e) => {
              e.preventDefault();
              const body = Object.fromEntries(new FormData(e.currentTarget));
              setBusy(true); setNote("");
              try {
                const r = await portalSend("POST", `/invoices/${i.id}/pay`, body, `/portal/projects/${projectId}`);
                if (!r) return;
                const data = (r.json as { data?: { redirectUrl?: string } }).data;
                if (!r.ok) setNote(r.json.error?.message ?? "The payment could not be started.");
                else if (data?.redirectUrl) window.location.assign(data.redirectUrl);
                else setNote("Check your phone and enter your M-Pesa PIN. Reload this page once you have paid.");
              } catch { setNote("We could not reach the server. Check your phone before trying again."); } finally { setBusy(false); }
            }}>
              <label>Pay with<select name="method" className="ml-2 rounded border border-edge bg-navy p-1"><option value="mpesa">M-Pesa</option><option value="stripe">Card</option></select></label>
              <label>M-Pesa number<input name="phone" type="tel" placeholder="0712 345 678" className="ml-2 rounded border border-edge bg-navy p-1" /></label>
              <button disabled={busy} aria-label={`Pay ${i.number}`} className="rounded-full bg-signal px-5 py-2 font-medium text-ink disabled:opacity-60">Pay</button>
            </form>}
          </li>
        ))}
      </ul>
    </section>
  );
}
