"use client";
import { useState } from "react";
import { adminSend, message } from "@/lib/admin/request";
import { inputCls } from "@/components/admin/ui";

export type Role = { title: string; location: string; type: string; summary: string; applyUrl: string };
const keys = ["title", "location", "type", "summary", "applyUrl"] as const;

export function CareersForm({ roles }: { roles: Role[] }) {
  const [note, setNote] = useState("");
  return (
    <form className="max-w-2xl space-y-4 text-sm" onSubmit={async (e) => {
      e.preventDefault();
      const lines = String(new FormData(e.currentTarget).get("roles")).split("\n").filter((l) => l.trim());
      const next = lines.map((l) => { const parts = l.split("|").map((p) => p.trim()); return Object.fromEntries(keys.map((k, i) => [k, parts[i] ?? ""])); });
      try {
        const r = await adminSend("PUT", "/settings/careers", { roles: next });
        if (r) setNote(r.ok ? "Saved." : message(r, "Could not save."));
      } catch { setNote("Could not reach the server."); }
    }}>
      <h1 className="font-display text-3xl font-semibold">Open roles</h1>
      <p className="text-mist/70">One role per line: Title | Location | Type | Summary | Apply link. Only the title is required. The careers page appears only when recruitment is switched on in the website settings.</p>
      <label className="block">Roles<textarea name="roles" rows={8} defaultValue={roles.map((r) => keys.map((k) => r[k]).join(" | ")).join("\n")} className={inputCls} /></label>
      <button className="rounded-full bg-signal px-5 py-2 font-medium text-ink">Save roles</button>
      {note && <p role="status">{note}</p>}
    </form>
  );
}
