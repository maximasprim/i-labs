import { z } from "@/lib/zod";

export const consultSchema = z.object({
  fullName: z.string().trim().min(2, "Enter your full name.").max(120),
  email: z.string().trim().email("Enter a valid email address.").max(200),
  topic: z.string().trim().max(500, "Keep this under 500 characters.").optional().or(z.literal("")),
  startsAt: z.string().refine((v) => !Number.isNaN(Date.parse(v)), "Choose a time."),
  timezone: z.string().min(1, "Choose your time zone.").max(64),
  consent: z.literal(true, { message: "Please agree to the privacy notice so we can respond." }),
  website: z.string().max(0).optional().or(z.literal("")), // honeypot
}).strict();

export type ConsultInput = z.infer<typeof consultSchema>;
