import type { Metadata } from "next";
import { adminFetch } from "@/lib/admin/api";
import { Forbidden, Unavailable } from "@/components/admin/ui";
import { CompanyForm, LeadOptionsForm, NotificationsForm } from "@/components/admin/SettingsForms";
import type { CompanyDetails, LeadOptionSettings, NotificationSettings } from "@/lib/admin/settings";

export const metadata: Metadata = { title: "Settings" };
export const dynamic = "force-dynamic";

export default async function Settings() {
  const [company, notify, choices] = await Promise.all([adminFetch<CompanyDetails>("/settings/company"), adminFetch<NotificationSettings>("/settings/notifications"), adminFetch<LeadOptionSettings>("/settings/lead-options")]);
  if (company.status === "forbidden" || notify.status === "forbidden" || choices.status === "forbidden") return <Forbidden />;
  if (company.status !== "ok" || notify.status !== "ok" || choices.status !== "ok") return <Unavailable />;
  return (
    <div className="max-w-3xl space-y-14">
      <section aria-labelledby="company-h">
        <h1 id="company-h" className="font-display text-3xl font-semibold">Company details</h1>
        <p className="mt-3 text-mist/75">What visitors see in the footer, on the contact page and in search results. Anything you leave empty is simply not shown; nothing is made up.</p>
        <div className="mt-8"><CompanyForm initial={company.data} /></div>
      </section>
      <section aria-labelledby="notify-h2">
        <h2 id="notify-h2" className="font-display text-2xl font-semibold">Notifications</h2>
        <p className="mt-3 text-mist/75">The people who are emailed when a visitor sends an inquiry, a project brief or a consultation request.</p>
        <div className="mt-6"><NotificationsForm initial={notify.data} /></div>
      </section>
      <section aria-labelledby="choices-h">
        <h2 id="choices-h" className="font-display text-2xl font-semibold">Budget ranges and timelines</h2>
        <p className="mt-3 text-mist/75">The choices visitors see on the inquiry form, the Project Builder and in the assistant&apos;s project brief. Change them to suit your market and currency.</p>
        <div className="mt-6"><LeadOptionsForm initial={choices.data} /></div>
      </section>
    </div>
  );
}
