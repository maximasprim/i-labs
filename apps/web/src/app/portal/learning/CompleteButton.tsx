"use client";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { portalSend } from "@/lib/portal/request";

export type Question = { id: string; prompt: string; options: string[] };

export function CompleteButton({ id, title, questions = [] }: { id: string; title: string; questions?: Question[] }) {
  const router = useRouter();
  const [error, setError] = useState("");
  return (
    <form className="mt-4 space-y-4" onSubmit={async (e) => {
      e.preventDefault();
      const data = new FormData(e.currentTarget);
      const answers = Object.fromEntries(questions.map((q) => [q.id, Number(data.get(q.id))]));
      setError("");
      const r = await portalSend("POST", `/learning/lessons/${id}/complete`, { answers }, "/portal/learning").catch(() => undefined);
      if (r === null) return; // sent to sign in
      if (!r?.ok) setError(r?.json.error?.message ?? "That did not save. Try again.");
      else router.refresh();
    }}>
      {questions.map((q) => (
        <fieldset key={q.id}>
          <legend className="font-medium">{q.prompt}</legend>
          {q.options.map((o, i) => <label key={i} className="mt-1 flex gap-2 text-sm"><input type="radio" name={q.id} value={i} required />{o}</label>)}
        </fieldset>
      ))}
      <button aria-label={`Mark ${title} complete`} className="rounded-full border border-edge px-4 py-1.5 text-sm">{questions.length ? "Check answers and complete" : "Mark complete"}</button>
      {error && <p role="alert" className="text-sm text-danger">{error}</p>}
    </form>
  );
}
