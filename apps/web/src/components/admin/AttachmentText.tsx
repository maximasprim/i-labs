"use client";
import { useState } from "react";
import { adminSend, message } from "@/lib/admin/request";

export function AttachmentText({ id, name }: { id: string; name: string }) {
  const [text, setText] = useState("");
  if (!/\.(pdf|docx|txt)$/i.test(name)) return null;
  return (
    <>
      <button type="button" aria-label={`Show text of ${name}`} className="rounded-full border border-edge px-4 py-1.5 text-xs" onClick={async () => {
        try {
          const r = await adminSend("POST", `/uploads/${id}/text`, {});
          if (r) setText(r.ok ? (r.json as { data: { text: string } }).data.text || "No text found (it may be a scanned image)." : message(r, "Could not read the file."));
        } catch { setText("Could not reach the server."); }
      }}>Show text</button>
      {text && <pre className="mt-2 max-h-72 w-full overflow-auto whitespace-pre-wrap rounded border border-edge p-3 text-xs" tabIndex={0}>{text}</pre>}
    </>
  );
}
