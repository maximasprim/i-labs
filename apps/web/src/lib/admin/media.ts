export type MediaItem = { id: string; name: string; alt: string; kind: "png" | "jpeg"; size: number; width: number; height: number; url: string; uploadedBy: string; createdAt: string };

/** One line for a portfolio or product "Images" box: the address, a bar, then the description. */
export const mediaLine = (m: Pick<MediaItem, "url" | "alt">) => `${m.url} | ${m.alt.replace(/[\r\n]+/g, " ")}`;

/** Markdown for an article. Characters that would end the description early are escaped. */
export const mediaMarkdown = (m: Pick<MediaItem, "url" | "alt">) => `![${m.alt.replace(/[\r\n]+/g, " ").replace(/([\\\[\]])/g, "\\$1")}](${m.url})`;

/** Adds a line to the end of a multi-line box, without leaving blank lines. */
export const appendLine = (text: string, line: string) => (text.trim() === "" ? line : `${text.replace(/\s+$/, "")}\n${line}`);

/** Puts a snippet at the caret, on its own paragraph, and returns the new text and where the caret should go. */
export function insertAtCaret(text: string, caret: number, snippet: string): { text: string; caret: number } {
  const at = Math.max(0, Math.min(caret, text.length));
  const before = text.slice(0, at), after = text.slice(at);
  const lead = before === "" || before.endsWith("\n\n") ? "" : before.endsWith("\n") ? "\n" : "\n\n";
  const trail = after === "" || after.startsWith("\n\n") ? "" : after.startsWith("\n") ? "\n" : "\n\n";
  const inserted = lead + snippet + trail;
  return { text: before + inserted + after, caret: before.length + lead.length + snippet.length };
}

/** A quick check before sending a picture. The API makes the real decision (it reads the file). */
export function checkPicture(file: { name: string; size: number }, maxBytes: number): string | null {
  const ext = file.name.slice(file.name.lastIndexOf(".")).toLowerCase();
  if (file.size === 0) return "That file is empty.";
  if (![".png", ".jpg", ".jpeg"].includes(ext)) return "Only PNG and JPEG pictures can be added.";
  if (file.size > maxBytes) return `That picture is larger than ${Math.round(maxBytes / (1024 * 1024))} MB.`;
  return null;
}
