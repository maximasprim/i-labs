import type { Metadata } from "next";
import { site } from "@/config/site";
import { LegalPage } from "@/components/LegalPage";

export const metadata: Metadata = { title: "Cookie Policy", alternates: { canonical: "/cookies" } };

export default function Cookies() {
  const on = site.analytics.enabled;
  return (
    <LegalPage title="Cookie Policy" updated="December 2026">
      <h2>Current status</h2>
      {on ? (
        <>
          <p>This website can use analytics to count which pages and buttons are used. It is off until you accept it in the banner shown on your first visit, and it stays off if you decline or if your browser sends a Global Privacy Control or Do Not Track signal.</p>
          <h2>What analytics records</h2>
          <p>Page addresses, the referring site, and a few named events: a call-to-action button was clicked, a service or article page was viewed, a project form or consultation request was started or sent, and the assistant was opened. It never receives what you type into any form, and nothing that identifies you personally is added by this site. The analytics service is configured as <strong>{new URL(site.analytics.scriptSrc).hostname}</strong>; its own policy describes what it stores, so check it matches what you expect before relying on this page.</p>
          <h2>Your choice</h2>
          <p>Your choice is saved in your browser&apos;s local storage on this device (it is not sent to us). You can change it at any time with &quot;Cookie preferences&quot; in the footer. Declining does not affect any part of the site.</p>
        </>
      ) : (
        <>
          <p>At the time of writing this website does not set analytics, advertising or tracking cookies. It uses no cookies that need your consent.</p>
          <h2>If this changes</h2>
          <p>If we add analytics or other optional cookies, we will list each one here, explain its purpose and duration, and ask for your consent before it is used. You will be able to change your choice at any time.</p>
        </>
      )}
      <h2>Your browser</h2>
      <p>You can also block or delete cookies and site data in your browser settings.</p>
    </LegalPage>
  );
}
