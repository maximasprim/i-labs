import { z } from "@/lib/zod";

export const inquirySchema = z.object({
  fullName: z.string().trim().min(2, "Enter your full name.").max(120),
  email: z.string().trim().email("Enter a valid email address.").max(200),
  organization: z.string().trim().max(160).optional().or(z.literal("")),
  country: z.string().trim().max(80).optional().or(z.literal("")),
  serviceSlug: z.string().max(60).optional().or(z.literal("")),
  description: z.string().trim().min(20, "Describe the project in at least 20 characters.").max(4000),
  budgetRange: z.string().max(60).optional().or(z.literal("")),
  timeline: z.string().max(60).optional().or(z.literal("")),
  contactMethod: z.enum(["email", "phone", "whatsapp"]).default("email"),
  consent: z.literal(true, { message: "Please agree to the privacy notice so we can respond." }),
  website: z.string().max(0).optional().or(z.literal("")), // honeypot
  // Ids of files already uploaded through /api/uploads. The API attaches them to the inquiry, or refuses the whole request.
  attachmentIds: z.array(z.string().uuid()).max(10).default([]),
});

export type InquiryInput = z.infer<typeof inquirySchema>;
/** What the form holds while it is being filled in: fields with defaults may still be missing. */
export type InquiryFormValues = z.input<typeof inquirySchema>;
