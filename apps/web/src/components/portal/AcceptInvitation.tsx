"use client";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { acceptPath } from "@/lib/portal/session";
import { portalSend } from "@/lib/portal/request";

export function AcceptInvitation({ token, organizationName }: { token: string; organizationName: string }) {
  const router = useRouter();
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [fieldError, setFieldError] = useState("");

  async function accept(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true); setError(""); setFieldError("");
    try {
      const r = await portalSend("POST", "/invitations/accept", { token, fullName: name.trim() }, acceptPath(token));
      if (!r) return;
      if (r.ok) { router.push("/portal"); router.refresh(); return; }
      if (r.status === 422) setFieldError(r.json.error?.fields?.fullName ?? "Enter your name.");
      else setError(r.json.error?.message ?? "Could not accept this invitation.");
    } catch {
      setError("We could not reach the server. Try again.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <form onSubmit={accept} className="mt-6 space-y-4" noValidate>
      <div className="text-sm">
        <label htmlFor="fullName">Your name</label>
        <input id="fullName" autoComplete="name" required maxLength={120} value={name} onChange={(e) => setName(e.target.value)} aria-invalid={!!fieldError} aria-describedby={fieldError ? "fullName-err" : undefined}
          className="mt-1 w-full rounded-lg border border-edge bg-navy px-3 py-2 text-sm text-white" />
        {fieldError && <p id="fullName-err" role="alert" className="mt-1 text-xs text-danger">{fieldError}</p>}
      </div>
      {error && <p role="alert" className="text-sm text-danger">{error}</p>}
      <button disabled={busy} className="w-full rounded-full bg-signal px-5 py-2.5 text-sm font-medium text-ink hover:bg-white disabled:opacity-60">{busy ? "Joining…" : `Join ${organizationName}`}</button>
    </form>
  );
}
