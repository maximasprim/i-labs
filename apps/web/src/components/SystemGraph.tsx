"use client";
import { useState } from "react";

// The hero's single memorable element: a living map of the capabilities, joined through one core.
const nodes = [
  { id: "web", slug: "web-development", label: "Web", x: 90, y: 70 },
  { id: "software", slug: "custom-software", label: "Software", x: 250, y: 30 },
  { id: "ai", slug: "ai-ml", label: "AI", x: 410, y: 80 },
  { id: "data", slug: "data-analytics", label: "Data", x: 440, y: 220 },
  { id: "security", slug: "cybersecurity", label: "Security", x: 330, y: 330 },
  { id: "cloud", slug: "cloud-devops", label: "Cloud", x: 150, y: 320 },
  { id: "mobile", slug: "mobile-apps", label: "Mobile", x: 50, y: 200 },
];
const core = { x: 250, y: 190 };

export function SystemGraph() {
  const [active, setActive] = useState<string | null>(null);
  return (
    <svg viewBox="0 0 500 360" role="group" aria-label="Map of PriMus capabilities connected through one engineering core" className="h-full w-full">
      {/* The outer ring shows the parts talking to each other, not only to the core. */}
      <polygon points={nodes.map((n) => `${n.x},${n.y}`).join(" ")} className="edge-flow fill-none stroke-edge" strokeDasharray="3 7" />
      {nodes.map((n) => (
        <line key={n.id} x1={core.x} y1={core.y} x2={n.x} y2={n.y}
          className={active === n.id ? "stroke-signal" : "stroke-edge"} strokeWidth={active === n.id ? 2 : 1} />
      ))}
      {/* Requests travelling in and replies travelling out. Hidden for people who ask for less motion. */}
      {nodes.map((n, i) => (
        <circle key={n.id} r={active === n.id ? 5 : 3} className={`packet ${i % 2 ? "fill-volt" : "fill-signal"}`} aria-hidden="true">
          <animateMotion dur={`${2.6 + (i % 3) * 0.7}s`} begin={`-${i * 0.35}s`} repeatCount="indefinite"
            path={i % 2 ? `M${core.x} ${core.y}L${n.x} ${n.y}` : `M${n.x} ${n.y}L${core.x} ${core.y}`} />
        </circle>
      ))}
      <circle cx={core.x} cy={core.y} r="34" className="core-ring fill-none stroke-volt" aria-hidden="true" />
      <circle cx={core.x} cy={core.y} r="34" className="fill-navy stroke-volt" strokeWidth="2" />
      <text x={core.x} y={core.y + 5} textAnchor="middle" className="fill-mist" fontSize="13" fontWeight="600">PriMus</text>
      {nodes.map((n, i) => (
        <a key={n.id} href={`/services/${n.slug}`} aria-label={n.label}
          onMouseEnter={() => setActive(n.id)} onMouseLeave={() => setActive(null)}
          onFocus={() => setActive(n.id)} onBlur={() => setActive(null)} style={{ cursor: "pointer" }}>
          <circle cx={n.x} cy={n.y} r={active === n.id ? 28 : 25} strokeWidth="1.5" className="node-live fill-navy stroke-signal" style={{ animationDelay: `${i * 0.4}s`, transition: "r .2s" }} />
          <text x={n.x} y={n.y + 4} textAnchor="middle" className="fill-mist" fontSize="10">{n.label}</text>
        </a>
      ))}
    </svg>
  );
}
