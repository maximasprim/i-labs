"use client";
import { useState } from "react";
import { adminSend, message } from "@/lib/admin/request";
import { inputCls } from "@/components/admin/ui";

export type HomeSettings = { heroTitle: string; heroText: string; ctaTitle: string; ctaText: string; hidden: string[] };
const sections = [["explorer", "Start from your challenge"], ["industries", "Industries"], ["work", "Selected work"], ["process", "How we work"], ["insights", "Latest insights"], ["technology", "Technology"]];

export function HomeForm({ initial }: { initial: HomeSettings }) {
  const [note, setNote] = useState("");
  const field = (name: keyof HomeSettings, label: string, max: number) => (
    <label className="block">{label}<input name={name} maxLength={max} defaultValue={String(initial[name])} className={inputCls} /></label>
  );
  return (
    <form className="max-w-xl space-y-4 text-sm" onSubmit={async (e) => {
      e.preventDefault();
      const v = new FormData(e.currentTarget);
      setNote("");
      try {
        const r = await adminSend("PUT", "/settings/home", { heroTitle: v.get("heroTitle"), heroText: v.get("heroText"), ctaTitle: v.get("ctaTitle"), ctaText: v.get("ctaText"),
          hidden: sections.map(([id]) => id).filter((id) => !v.has(id)) });
        if (r) setNote(r.ok ? "Saved. The home page is updated." : message(r, "Could not save."));
      } catch { setNote("Could not reach the server."); }
    }}>
      <h1 className="font-display text-3xl font-semibold">Home page</h1>
      <p className="text-mist/70">Leave a box empty to keep the built-in wording.</p>
      {field("heroTitle", "Headline", 90)}
      {field("heroText", "Supporting text", 300)}
      {field("ctaTitle", "Closing headline", 90)}
      {field("ctaText", "Closing text", 300)}
      <fieldset><legend className="font-semibold">Sections shown</legend>
        {sections.map(([id, label]) => <label key={id} className="mt-1 flex gap-2"><input type="checkbox" name={id} defaultChecked={!initial.hidden.includes(id)} />{label}</label>)}
      </fieldset>
      <button className="rounded-full bg-signal px-5 py-2 font-medium text-ink">Save home page</button>
      {note && <p role="status">{note}</p>}
    </form>
  );
}
