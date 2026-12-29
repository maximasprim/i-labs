"use client";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { adminSend, message } from "@/lib/admin/request";
import { inputCls } from "../ui";
import type { Invoice } from "@/components/portal/Invoices";

export function InvoicesAdmin({ invoices, projectId }: { invoices: Invoice[]; projectId: string }) {
  const router = useRouter();
  const [error, setError] = useState("");
  async function send(method: "POST" | "PATCH", path: string, body: unknown) {
    setError("");
    try {
      const r = await adminSend(method, path, body);
      if (!r) return false;
      if (!r.ok) setError(message(r, "That did not work."));
      router.refresh();
      return r.ok;
    } catch { setError("Could not reach the server."); return false; }
  }
  const small = "rounded-full border border-edge px-3 py-1 text-xs";
  return (
    <section aria-labelledby="inv-h">
      <h2 id="inv-h" className="font-display text-2xl font-semibold">Invoices</h2>
      {error && <p role="alert" className="mt-2 text-sm text-danger">{error}</p>}
      <ul className="mt-4 space-y-2 text-sm">
        {invoices.map((i) => (
          <li key={i.id}>{i.number}, KES {i.amountKes.toLocaleString("en-KE")}, {i.description}, due {i.dueOn} ({i.status}){" "}
            {i.status === "open" && (["paid", "void"] as const).map((s) => <button key={s} type="button" className={`${small} mr-2`} aria-label={`Mark ${i.number} ${s}`}
              onClick={() => { if (window.confirm(`Mark ${i.number} ${s}? This cannot be undone.`)) void send("PATCH", `/portal/invoices/${i.id}`, { status: s }); }}>Mark {s}</button>)}
          </li>
        ))}
      </ul>
      <form className="mt-4 max-w-xl space-y-3 text-sm" onSubmit={async (e) => {
        e.preventDefault();
        const f = e.currentTarget; const v = new FormData(f);
        if (await send("POST", `/portal/projects/${projectId}/invoices`, { description: v.get("description"), amountKes: Number(v.get("amount")), dueOn: v.get("due") })) f.reset();
      }}>
        <label className="block">Invoice for<input name="description" required maxLength={500} className={inputCls} /></label>
        <label className="block">Amount in KES<input name="amount" type="number" min={1} required className={inputCls} /></label>
        <label className="block">Payment due date<input name="due" type="date" required className={inputCls} /></label>
        <button className="rounded-full bg-signal px-5 py-2 font-medium text-ink">Issue invoice</button>
        <p className="text-xs text-mist/70">The client sees it at once. No tax is added.</p>
      </form>
    </section>
  );
}
