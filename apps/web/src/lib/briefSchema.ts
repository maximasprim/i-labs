import { z } from "@/lib/zod";
import { builderCategories } from "@/data/builder";

const item = z.string().trim().min(1).max(80);

export const briefSchema = z.object({
  category: z.string().refine((c) => builderCategories.some((x) => x.id === c), "Choose a project type."),
  features: z.array(item).max(20),
  platforms: z.array(item).max(10),
  objectives: z.string().trim().min(10, "Describe your objectives in at least 10 characters.").max(1500),
  audience: z.string().trim().min(3, "Tell us who this is for.").max(500),
  integrations: z.array(item).max(12),
  timeline: z.string().max(60).optional().or(z.literal("")),
  budgetRange: z.string().max(60).optional().or(z.literal("")),
  extra: z.string().trim().max(1500).optional().or(z.literal("")),
  requestConsultation: z.boolean().default(false),
  fromAssistant: z.boolean().optional(), // the brief was prepared by the chat assistant (a label for reporting)
  fullName: z.string().trim().min(2, "Enter your full name.").max(120),
  email: z.string().trim().email("Enter a valid email address.").max(200),
  organization: z.string().trim().max(160).optional().or(z.literal("")),
  country: z.string().trim().max(80).optional().or(z.literal("")),
  contactMethod: z.enum(["email", "phone", "whatsapp"]).default("email"),
  consent: z.literal(true, { message: "Please agree to the privacy notice so we can respond." }),
  website: z.string().max(0).optional().or(z.literal("")),
});

export type BriefFormInput = z.infer<typeof briefSchema>;
