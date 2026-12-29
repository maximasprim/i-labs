export type Challenge = { id: string; label: string; services: string[]; cta: string };

export const challenges: Challenge[] = [
  { id: "automate", label: "I need to automate my business", services: ["custom-software", "ai-ml", "system-architecture"], cta: "Plan my automation" },
  { id: "saas", label: "I want to build a SaaS product", services: ["custom-software", "ui-ux", "cloud-devops"], cta: "Scope my product" },
  { id: "ai", label: "I need AI in my operations", services: ["ai-ml", "data-analytics", "system-architecture"], cta: "Explore AI options" },
  { id: "security", label: "My organization needs better security", services: ["cybersecurity", "cloud-devops", "training"], cta: "Request a security review" },
  { id: "modernize", label: "I need to modernize an existing system", services: ["it-consulting", "system-architecture", "cloud-devops"], cta: "Assess my system" },
  { id: "training", label: "I want to train my team in AI", services: ["training", "ai-ml"], cta: "Plan team training" },
  { id: "web", label: "I need a complete website and digital presence", services: ["web-development", "ui-ux", "maintenance"], cta: "Start my website" },
];
