"use client";
import { useState } from "react";

type Step = { factorId: string; secret?: string; uri?: string };

export function MfaForm() {
  const [step, setStep] = useState<Step | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  async function send(body: object) {
    setBusy(true); setError("");
    try {
      const res = await fetch("/api/admin/mfa", { method: "POST", headers: { "Content-Type": "application/json", "X-Requested-With": "pm-admin" }, body: JSON.stringify(body) });
      const json = await res.json();
      if (res.status === 401) window.location.assign("/admin/login?expired=1");
      else if (!res.ok) setError(json.error.message);
      else if (json.done) window.location.assign("/admin");
      else setStep(json);
    } catch { setError("Could not reach the server."); } finally { setBusy(false); }
  }
  const button = "rounded-full bg-signal px-6 py-3 text-sm font-medium text-ink disabled:opacity-60";
  return (
    <>
      {!step && <button type="button" disabled={busy} className={`${button} mt-6`} onClick={() => void send({})}>Continue</button>}
      {step?.secret && <p className="mt-6 text-sm">Add this key to your authenticator app, or <a className="underline" href={step.uri}>open it on this device</a>:<code className="mt-2 block break-all rounded border border-edge p-3">{step.secret}</code></p>}
      {step && <form className="mt-4 space-y-3" onSubmit={(e) => { e.preventDefault(); void send({ code: new FormData(e.currentTarget).get("code") }); }}>
        <label className="block text-sm">6-digit code<input name="code" inputMode="numeric" autoComplete="one-time-code" required pattern="\d{6}" className="mt-1 w-full rounded-lg border border-edge bg-navy px-3 py-2 text-white" /></label>
        <button disabled={busy} className={button}>Verify</button>
      </form>}
      {error && <p role="alert" className="mt-3 text-sm text-danger">{error}</p>}
    </>
  );
}
