"use client";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { adminSend, message } from "@/lib/admin/request";

export type Payment = { id: string; provider: string; amountKes: number; status: string; receipt: string; refundRef: string; paidFor: string };

export function Payments({ payments }: { payments: Payment[] }) {
  const router = useRouter();
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  return (
    <div>
      <h1 className="font-display text-3xl font-semibold">Payments</h1>
      <p className="mt-2 text-sm text-mist/70">A refund returns the whole amount, voids the invoice or cancels the registration, and cannot be undone. Unenrol the student separately.</p>
      {note && <p role="alert" className="mt-3 text-sm text-danger">{note}</p>}
      {payments.length === 0 && <p className="mt-4">No payments yet.</p>}
      <ul className="mt-4 space-y-3">
        {payments.map((p) => (
          <li key={p.id} className="rounded-2xl border border-edge p-4 text-sm">
            <p className="font-semibold">KES {p.amountKes.toLocaleString("en-KE")}, {p.provider === "mpesa" ? "M-Pesa" : "Card"}, {p.paidFor}</p>
            {p.status === "refunded" ? <p>Refunded ({p.refundRef})</p> : (
              <form className="mt-2 flex flex-wrap items-end gap-3" onSubmit={async (e) => {
                e.preventDefault();
                const code = new FormData(e.currentTarget).get("code") ?? "";
                if (!window.confirm(`Refund KES ${p.amountKes} for ${p.paidFor}?`)) return;
                setBusy(true); setNote("");
                try {
                  const r = await adminSend("POST", `/payments/${p.id}/refund`, { mpesaCode: code });
                  if (r && !r.ok) setNote(message(r, "The refund did not go through."));
                  router.refresh();
                } catch { setNote("Could not reach the server. Check the payment provider before trying again."); } finally { setBusy(false); }
              }}>
                {p.provider === "mpesa" && <label>M-Pesa refund code<input name="code" required className="ml-2 rounded border border-edge bg-navy p-1" /></label>}
                <button disabled={busy} className="rounded-full border border-danger px-4 py-1 text-danger">{p.provider === "mpesa" ? "Record refund" : "Refund to card"}</button>
              </form>
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}
