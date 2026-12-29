// Configurable options for the Smart Project Builder. Edit here; no code changes needed.
export type BuilderCategory = { id: string; label: string; description: string; features: string[]; suggestedService: string };

export const builderCategories: BuilderCategory[] = [
  { id: "website", label: "Website or web application", description: "Corporate site, web app or landing pages.", suggestedService: "web-development",
    features: ["User accounts and login", "Admin dashboard", "Online payments", "Content management", "Search and filtering", "Multiple languages", "Booking or scheduling", "Email or SMS notifications", "Reporting and analytics", "File uploads and document storage"] },
  { id: "saas", label: "SaaS product", description: "A subscription software product for many customers.", suggestedService: "custom-software",
    features: ["Multi-tenant organizations", "Subscription plans and billing", "Roles and permissions", "Admin dashboard", "Usage analytics", "Public API", "Audit logs", "Guided onboarding"] },
  { id: "automation", label: "Business automation", description: "Replace manual, repetitive work with workflows.", suggestedService: "custom-software",
    features: ["Approval workflows", "Document processing", "Scheduled reports", "Reminders and notifications", "Data sync between systems", "Process status dashboard"] },
  { id: "ai", label: "AI-powered solution", description: "Assistants, document intelligence or predictions.", suggestedService: "ai-ml",
    features: ["Chat assistant", "Search over your documents", "Data extraction from documents", "Recommendations or predictions", "Human review of AI output", "Quality and usage monitoring"] },
  { id: "mobile", label: "Mobile app", description: "Android, iOS or cross-platform.", suggestedService: "mobile-apps",
    features: ["Account login", "Push notifications", "Offline mode", "Camera or scanning", "Location features", "In-app payments"] },
  { id: "store", label: "Online store", description: "Sell products or services online.", suggestedService: "web-development",
    features: ["Product catalogue", "Cart and checkout", "Inventory management", "Order tracking", "Discounts and coupons", "Customer accounts"] },
  { id: "portal", label: "Customer or partner portal", description: "A secure area for clients, members or partners.", suggestedService: "custom-software",
    features: ["Secure login", "Document sharing", "Status tracking", "Messaging or requests", "Invoices and payments", "Admin management"] },
  { id: "security", label: "Security or modernization", description: "Improve security or upgrade an existing system.", suggestedService: "cybersecurity",
    features: ["Security assessment", "Access control review", "Backup and recovery plan", "Staff awareness training", "Legacy system review", "Cloud migration planning"] },
];

export const builderPlatforms = ["Web", "Android", "iOS", "Desktop", "WhatsApp or chat channel", "API only"];

export const builderIntegrations = [
  "Mobile money or card payments", "Email or SMS provider", "WhatsApp Business", "Accounting or ERP system",
  "Maps and location", "Other third-party APIs", "AI or language model features", "Single sign-on or identity provider",
];

// Indicative scope size from the number of selections. Thresholds are configurable and are NOT a price or a timeline.
export const scopeThresholds = { small: 5, medium: 10 };
