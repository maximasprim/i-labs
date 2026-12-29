"use client";
import { useState } from "react";
import { adminSend, message } from "@/lib/admin/request";

export function DeleteLead({ id, role }: { id: string; role: string }) {
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  if (role !== "owner" && role !== "admin") return null;
  async function erase() {
    if (!window.confirm("Permanently delete this lead, its notes, files and consultations? This cannot be undone.")) return;
    setBusy(true); setError("");
    try {
      const r = await adminSend("DELETE", `/leads/${id}`);
      if (!r) return;
      if (r.ok) window.location.href = "/admin/leads";
      else setError(message(r, "Could not delete this lead."));
    } catch { setError("Could not reach the server."); } finally { setBusy(false); }
  }
  return (
    <section className="mt-12 border-t border-edge pt-6">
      <button type="button" disabled={busy} onClick={erase} className="rounded-full border border-danger px-4 py-2 text-sm text-danger disabled:opacity-60">Delete lead permanently</button>
      {error && <p role="alert" className="mt-2 text-sm text-danger">{error}</p>}
    </section>
  );
}
