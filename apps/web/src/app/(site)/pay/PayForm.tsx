"use client";
import { useState } from "react";

const field = "mt-1 w-full rounded-lg border border-edge bg-navy px-3 py-2 text-white";

export function PayForm() {
  const [method, setMethod] = useState("mpesa");
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState("");
  const [error, setError] = useState("");
  return (
    <form className="mt-6 space-y-4 text-sm" onSubmit={async (e) => {
      e.preventDefault();
      const body = Object.fromEntries(new FormData(e.currentTarget));
      setBusy(true); setError(""); setNote("");
      try {
        const res = await fetch("/api/payments", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
        const json = await res.json();
        if (!res.ok) setError(json.error.message);
        else if (json.data.redirectUrl) window.location.assign(json.data.redirectUrl);
        else setNote(`Check your phone and enter your M-Pesa PIN to pay KES ${json.data.amountKes}. We will email you once it is confirmed.`);
      } catch { setError("We could not send the request."); } finally { setBusy(false); }
    }}>
      <label className="block">Registration reference<input name="reference" required placeholder="TR-…" className={field} /></label>
      <label className="block">Email used to register<input name="email" type="email" required className={field} /></label>
      <fieldset><legend>Pay with</legend>
        {[["mpesa", "M-Pesa"], ["stripe", "Card"]].map(([v, l]) => <label key={v} className="mr-6 inline-flex gap-2"><input type="radio" name="method" value={v} checked={method === v} onChange={() => setMethod(v)} />{l}</label>)}
      </fieldset>
      {method === "mpesa" && <label className="block">M-Pesa phone number<input name="phone" type="tel" required placeholder="0712 345 678" className={field} /></label>}
      {error && <p role="alert" className="text-danger">{error}</p>}
      {note && <p role="status">{note}</p>}
      <button disabled={busy} className="rounded-full bg-signal px-6 py-3 font-medium text-ink disabled:opacity-60">Pay</button>
    </form>
  );
}
