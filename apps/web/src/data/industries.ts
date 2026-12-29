// These describe how technology can help in each sector. They are not claims of past industry experience.
export type Industry = { slug: string; name: string; note: string; needs: string[]; services: string[] };

export const industries: Industry[] = [
  { slug: "agriculture", name: "Agriculture and agritech", note: "Traceability, field data capture and supplier portals.",
    needs: ["Capturing field and harvest data reliably, even with weak connectivity", "Traceability from farm to buyer", "Supplier and cooperative portals", "Weather and yield analytics"], services: ["mobile-apps", "data-analytics", "custom-software"] },
  { slug: "fintech", name: "Financial services and fintech", note: "Secure transaction workflows, reporting and integrations.",
    needs: ["Secure onboarding and identity checks", "Payment and mobile money integrations", "Audit-ready reporting", "Strong access control and data protection"], services: ["custom-software", "cybersecurity", "system-architecture"] },
  { slug: "healthcare", name: "Healthcare and health technology", note: "Records workflows, scheduling and privacy-first data handling.",
    needs: ["Appointment and patient flow management", "Careful handling of sensitive records", "Integrations between clinical and admin systems", "Reporting for managers and funders"], services: ["custom-software", "cybersecurity", "data-analytics"] },
  { slug: "education", name: "Education and edtech", note: "Learning platforms, registration and progress tracking.",
    needs: ["Registration and fee workflows", "Learning content delivery", "Progress and attendance tracking", "Parent and student portals"], services: ["web-development", "custom-software", "training"] },
  { slug: "retail", name: "Retail and e-commerce", note: "Storefronts, inventory sync and payment integrations.",
    needs: ["Fast, conversion-focused storefronts", "Inventory and order synchronization", "Payment and delivery integrations", "Sales and customer reporting"], services: ["web-development", "custom-software", "data-analytics"] },
  { slug: "logistics", name: "Logistics and supply chain", note: "Tracking, dispatch tools and operational dashboards.",
    needs: ["Shipment and fleet tracking", "Dispatch and route workflows", "Partner and customer visibility", "Operational dashboards"], services: ["custom-software", "mobile-apps", "data-analytics"] },
  { slug: "hospitality", name: "Travel and hospitality", note: "Booking systems, guest messaging and channel integrations.",
    needs: ["Direct booking experiences", "Channel and calendar synchronization", "Guest communication workflows", "Occupancy and revenue reporting"], services: ["web-development", "custom-software", "ui-ux"] },
  { slug: "real-estate", name: "Real estate and property technology", note: "Listings, tenant portals and document workflows.",
    needs: ["Property listing and search", "Tenant and landlord portals", "Lease and document workflows", "Payment tracking and reminders"], services: ["web-development", "custom-software", "data-analytics"] },
  { slug: "manufacturing", name: "Manufacturing and industrial technology", note: "Production reporting, maintenance logs and integrations.",
    needs: ["Production and quality reporting", "Maintenance scheduling and logs", "Integrations with equipment and ERP systems", "Operational dashboards"], services: ["custom-software", "data-analytics", "system-architecture"] },
  { slug: "professional-services", name: "Professional services", note: "Client portals, case tracking and automation of routine work.",
    needs: ["Client portals for documents and updates", "Case and engagement tracking", "Automating repetitive admin work", "Secure document handling"], services: ["custom-software", "ai-ml", "cybersecurity"] },
  { slug: "ngo", name: "NGOs and development organizations", note: "Program data collection, reporting and donor dashboards.",
    needs: ["Data collection across programs and field teams", "Donor and impact reporting", "Beneficiary management with strong privacy", "Low-cost, maintainable tooling"], services: ["mobile-apps", "data-analytics", "custom-software"] },
  { slug: "government", name: "Government and public sector", note: "Citizen-facing services, records modernization and secure access.",
    needs: ["Digitizing records and approval workflows", "Citizen-facing service portals", "Identity and access control", "Security assessments and continuity planning"], services: ["it-consulting", "cybersecurity", "system-architecture"] },
];
