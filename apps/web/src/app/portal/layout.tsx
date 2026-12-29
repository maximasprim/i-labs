import type { Metadata } from "next";

// The client portal is private: it is never indexed and never cached.
export const metadata: Metadata = { robots: { index: false, follow: false }, title: { default: "Client portal", template: "%s | Client portal" } };

export default function PortalLayout({ children }: { children: React.ReactNode }) {
  return <>{children}</>;
}
