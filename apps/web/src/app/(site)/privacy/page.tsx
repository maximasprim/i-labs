import type { Metadata } from "next";
import { LegalPage } from "@/components/LegalPage";
import { site } from "@/config/site";
import { api } from "@/lib/api";
import { getCompany } from "@/lib/siteContent";
import { chatStorageNote, daysFromStatus, type AssistantStatus } from "@/lib/chatStorage";
import { attachmentNote, attachmentState } from "@/lib/attachmentNote";

export const metadata: Metadata = { title: "Privacy Policy", alternates: { canonical: "/privacy" } };

export default async function Privacy() {
  const company = await getCompany();
  const days = daysFromStatus(await api<AssistantStatus>("/assistant/status"));
  const files = attachmentNote(attachmentState(await api<unknown>("/uploads/config")), site.name);
  return (
    <LegalPage title="Privacy Policy" updated="October 2026">
      <h2>Who we are</h2>
      <p>{site.name} operates this website. Registered company name and address: [to be completed by {site.name}].{company.email ? ` Contact: ${company.email}.` : " Contact email: [to be completed]."}</p>
      <h2>What we collect</h2>
      <p>When you send a project inquiry or contact message we collect the details you enter: your name, email, organization, country, the service you are interested in, your project description, budget range, timeline and preferred contact method. If you book a consultation we also collect the time you chose, your time zone and an optional note about what you would like to discuss. We also record when you agreed to this policy.</p>
      <h2>Why we use it</h2>
      <ul>
        <li>To reply to your inquiry and discuss your project.</li>
        <li>To send you an automated confirmation with a reference number.</li>
        <li>To manage and follow up leads internally.</li>
      </ul>
      <p>We do not sell your personal data. Please do not include passwords or highly sensitive information in your message.</p>
      {files && (<><h2>File attachments</h2><p>{files}</p></>)}
      <h2>The AI assistant</h2>
      <p>If you use the chat assistant on this website, the messages you type are sent to an AI service provider so it can write a reply. Depending on how the site is configured, that provider is Google (Gemini), OpenAI or Anthropic. The assistant is clearly labelled as AI-generated, its answers are preliminary and are not a quote, and it never submits anything for you.</p>
      <p>{chatStorageNote(days)} Please do not type passwords, payment details or other sensitive information into the chat. Chat messages are only added to a project inquiry if you choose to continue to the project form and submit it.</p>
      <h2>Who can see it</h2>
      <p>Authorized {site.name} personnel can view inquiries. We use service providers to run the website, store data and send email. They process data on our behalf.</p>
      <h2>How long we keep it</h2>
      <p>Inquiry data is kept for [retention period to be set by {site.name}] and then deleted or anonymized.</p>
      <h2>Your rights</h2>
      <p>Depending on where you live, including under Kenya&apos;s Data Protection Act, 2019, you may have the right to access, correct or delete your data and to object to its processing. To make a request, contact us using the details above.</p>
      <h2>Cookies and analytics</h2>
      <p>See our Cookie Policy. {site.analytics.enabled ? "This site can use privacy-conscious analytics, but only after you accept it, and it never sends the contents of forms. It runs no advertising trackers." : "At the time of writing this site does not run analytics or advertising trackers."}</p>
      <h2>Changes</h2>
      <p>We will update this page when our practices change and show the date above.</p>
    </LegalPage>
  );
}
