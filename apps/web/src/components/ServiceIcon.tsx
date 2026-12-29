// One line icon per service, drawn for this site. Decorative: the service name is always beside it.
const paths: Record<string, string> = {
  "web-development": "M3 5h18v14H3z M3 9h18 M6 7h.01 M9 7h.01",
  "custom-software": "M8 8l-4 4 4 4 M16 8l4 4-4 4 M14 5l-4 14",
  "ai-ml": "M12 9a3 3 0 100 6 3 3 0 000-6z M12 3v6 M12 15v6 M4 7l5.5 3.5 M14.5 13.5L20 17 M4 17l5.5-3.5 M14.5 10.5L20 7",
  "system-architecture": "M9 3h6v5H9z M3 16h6v5H3z M15 16h6v5h-6z M12 8v4 M6 16v-4h12v4",
  "cybersecurity": "M12 3l8 3v6c0 5-3.500 8-8 9-4.500-1-8-4-8-9V6z M8.500 12l2.500 2.500 4.500-5",
  "cloud-devops": "M7 18a4 4 0 01-.5-8A6 6 0 0118 9.500 4.300 4.300 0 0117.500 18z",
  "mobile-apps": "M7 3h10v18H7z M11 18h2",
  "data-analytics": "M4 20V4 M4 20h16 M8 16v-4 M12 16V8 M16 16v-6",
  "ui-ux": "M4 20l1-5L16 4l4 4L9 19z M13 7l4 4",
  "it-consulting": "M12 3a9 9 0 100 18 9 9 0 000-18z M15.500 8.500l-2 5-5 2 2-5z",
  "training": "M2 9l10-5 10 5-10 5z M6 11.500V16c3 3 9 3 12 0v-4.500",
  "maintenance": "M14 6a4 4 0 005 5l-9 9a2.800 2.800 0 01-4-4l9-9z M14 6l3-3",
};
export function ServiceIcon({ slug }: { slug: string }) {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24" className="h-7 w-7 fill-none stroke-signal" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round">
      <path d={paths[slug] ?? "M12 3l9 9-9 9-9-9z"} />
    </svg>
  );
}
