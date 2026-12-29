"use client";
import { defaultLeadOptions, type LeadOptions } from "@/lib/leadOptions";
import { track } from "@/lib/analytics";
import { useCallback, useEffect, useRef, useState } from "react";
import { AttachmentPicker } from "@/components/AttachmentPicker";
import { takePrefill } from "@/lib/assistant";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { inquirySchema, type InquiryFormValues, type InquiryInput } from "@/lib/inquirySchema";
import { services as defaultServices, type Service } from "@/data/services";
import { site } from "@/config/site";

const field = "mt-1 w-full rounded-lg border border-edge bg-navy px-3 py-2.5 text-sm text-white placeholder:text-mist/70";

export function InquiryForm({ defaultService, services = defaultServices, options = defaultLeadOptions }: { defaultService?: string; services?: Pick<Service, "slug" | "title">[]; options?: LeadOptions }) {
  const [reference, setReference] = useState<string | null>(null);
  const started = useRef(false); // the first time the visitor touches the form; no field contents are ever reported
  const [serverError, setServerError] = useState<string | null>(null);
  const [uploading, setUploading] = useState(false);
  const { register, handleSubmit, setError, setValue, formState: { errors, isSubmitting } } = useForm<InquiryFormValues, unknown, InquiryInput>({
    resolver: zodResolver(inquirySchema),
    defaultValues: { serviceSlug: defaultService ?? "", contactMethod: "email", attachmentIds: [] },
  });

  const [prefilled, setPrefilled] = useState(false);
  useEffect(() => {
    const text = takePrefill();
    if (text) { setValue("description", text); setPrefilled(true); }
  }, [setValue]);

  // The hidden anti-spam field has no visible error message. If a browser's autofill ever fills it for a real person,
  // say that something went wrong instead of leaving them with a button that does nothing.
  function onInvalid(problems: Record<string, unknown>) {
    if (problems.website) setServerError("Something went wrong with this form. Please refresh the page and try again, or contact us directly.");
  }

  const setAttachments = useCallback((ids: string[]) => setValue("attachmentIds", ids), [setValue]);

  async function onSubmit(values: InquiryInput) {
    setServerError(null);
    // A file that is still uploading would be left out of the inquiry without anyone noticing, so wait for it.
    if (uploading) return setServerError("Your file is still being attached. Please wait a moment, then send your inquiry.");
    try {
      const res = await fetch("/api/inquiries", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(values) });
      const json = await res.json();
      if (res.ok) { track("project_form_complete"); return setReference(json.data.reference); }
      const fields = json.error?.fields as Record<string, string> | undefined;
      if (fields) Object.entries(fields).forEach(([k, m]) => setError(k as keyof InquiryInput, { message: m }));
      setServerError(json.error?.message ?? "Something went wrong. Please try again.");
    } catch {
      setServerError("We could not send your inquiry. Check your connection and try again.");
    }
  }

  if (reference) {
    return (
      <div role="status" className="rounded-2xl border border-signal bg-navy p-8">
        <h2 className="font-display text-2xl font-semibold">Inquiry received</h2>
        <p className="mt-3 text-mist/80">Your reference is <strong className="text-signal">{reference}</strong>. Keep it for any follow-up. Our team will review your brief and reply by your preferred contact method.</p>
      </div>
    );
  }

  const err = (k: keyof InquiryInput) => errors[k] && <p id={`err-${k}`} role="alert" className="mt-1 text-xs text-danger">{String(errors[k]?.message)}</p>;
  const aria = (k: keyof InquiryInput) => ({ "aria-invalid": !!errors[k], "aria-describedby": errors[k] ? `err-${k}` : undefined });

  return (
    <form onFocusCapture={() => { if (!started.current) { started.current = true; track("project_form_start"); } }} onSubmit={handleSubmit(onSubmit, onInvalid)} noValidate className="space-y-5">
      <div className="grid gap-5 md:grid-cols-2">
        <div className="text-sm"><label htmlFor="q-name">Full name</label><input id="q-name" className={field} autoComplete="name" {...aria("fullName")} {...register("fullName")} />{err("fullName")}</div>
        <div className="text-sm"><label htmlFor="q-email">Business email</label><input id="q-email" className={field} type="email" autoComplete="email" {...aria("email")} {...register("email")} />{err("email")}</div>
        <label className="text-sm">Company or organization<input className={field} autoComplete="organization" {...register("organization")} /></label>
        <label className="text-sm">Country<input className={field} autoComplete="country-name" {...register("country")} /></label>
        <label className="text-sm">Service needed
          <select className={field} {...register("serviceSlug")}>
            <option value="">Not sure yet</option>
            {services.map((s) => <option key={s.slug} value={s.slug}>{s.title}</option>)}
          </select>
        </label>
        <label className="text-sm">Preferred contact
          <select className={field} {...register("contactMethod")}>
            <option value="email">Email</option><option value="phone">Phone call</option><option value="whatsapp">WhatsApp</option>
          </select>
        </label>
        <label className="text-sm">Budget range
          <select className={field} {...register("budgetRange")}><option value="">Choose a range</option>{options.budgetRanges.map((b) => <option key={b}>{b}</option>)}</select>
        </label>
        <label className="text-sm">Timeline
          <select className={field} {...register("timeline")}><option value="">Choose a timeline</option>{options.timelines.map((t) => <option key={t}>{t}</option>)}</select>
        </label>
      </div>
      <div className="text-sm">
        <label htmlFor="q-desc">What do you want to achieve?</label>
        {prefilled && <p role="note" className="text-xs text-signal">Filled in from your chat with the assistant. Please check and edit it before sending.</p>}
        <textarea id="q-desc" rows={5} className={field} {...aria("description")} {...register("description")} />{err("description")}
      </div>
      <AttachmentPicker onChange={setAttachments} onBusyChange={setUploading} error={errors.attachmentIds ? String(errors.attachmentIds.message ?? "") : undefined} />
      <div className="absolute -left-[9999px]" aria-hidden="true"><label>Website<input tabIndex={-1} autoComplete="off" {...register("website")} /></label></div>
      <label className="flex items-start gap-3 text-sm text-mist/80">
        <input type="checkbox" className="mt-1" {...register("consent")} />
        <span>I agree that PriMus Solutions may use these details to respond to my inquiry.</span>
      </label>
      {err("consent")}
      {serverError && <p role="alert" className="text-sm text-danger">{serverError}</p>}
      <button disabled={isSubmitting} className="rounded-full bg-signal px-6 py-3 text-sm font-medium text-ink hover:bg-white disabled:opacity-60">
        {isSubmitting ? "Sending" : "Send inquiry"}
      </button>
      <p className="text-xs text-mist/60">Budget and timeline guidance is indicative only and is confirmed by our team.</p>
    </form>
  );
}
