import { site } from "@/config/site";

// The hero backdrop: the capability map drawn large and loud behind the headline. The core is at 0,0 and the parent places
// that point in the gap between the text and the buttons; the other nodes are laid out to stay clear of the words.
const nodes = [
  { slug: "web-development", label: "Web", x: -520, y: -250 },
  { slug: "custom-software", label: "Software", x: -285, y: 0 },
  { slug: "ai-ml", label: "AI", x: 520, y: -250 },
  { slug: "data-analytics", label: "Data", x: 590, y: -55 },
  { slug: "cybersecurity", label: "Security", x: 285, y: 0 },
  { slug: "cloud-devops", label: "Cloud", x: -480, y: 95 },
  { slug: "mobile-apps", label: "Mobile", x: -590, y: -65 },
];
const ring = ["Web", "AI", "Data", "Security", "Cloud", "Mobile"].map((l) => nodes.find((n) => n.label === l)!);

export function HeroNetwork() {
  return (
    <svg viewBox="-683 -360 1366 720" role="group" aria-label={`Map of ${site.name} capabilities`} className="hero-network h-full w-full overflow-visible">
      <polygon points={ring.map((n) => `${n.x},${n.y}`).join(" ")} className="edge-flow fill-none stroke-volt" strokeWidth="2" strokeDasharray="6 10" opacity=".7" />
      {nodes.map((n, i) => (
        <g key={n.slug} aria-hidden="true">
          <line x1="0" y1="0" x2={n.x} y2={n.y} className={i % 2 ? "stroke-volt" : "stroke-signal"} strokeWidth="2.5" opacity=".55" />
          {[0, 1, 2].map((k) => {
            const dur = 1.2 + (i % 3) * 0.3;
            return (
              <circle key={k} r={k === 0 ? 7 : 4} className={`packet ${(i + k) % 2 ? "fill-volt" : "fill-signal"}`}>
                <animateMotion dur={`${dur}s`} begin={`-${((k * dur) / 3).toFixed(2)}s`} repeatCount="indefinite"
                  path={i % 2 ? `M0 0L${n.x} ${n.y}` : `M${n.x} ${n.y}L0 0`} />
              </circle>
            );
          })}
        </g>
      ))}
      <g aria-hidden="true">
        {[0, 1, 2].map((k) => <circle key={k} r="58" className="core-ring fill-none stroke-signal" strokeWidth="3" style={{ animationDelay: `${k}s` }} />)}
        <circle r="70" className="core-orbit fill-none stroke-volt" strokeWidth="3" strokeDasharray="40 24" />
        <circle r="56" className="net-glow fill-navy stroke-volt" strokeWidth="4" />
        <text y="7" textAnchor="middle" className="fill-mist" fontSize="22" fontWeight="800">PriMus</text>
      </g>
      {nodes.map((n, i) => (
        <a key={n.slug} href={`/services/${n.slug}`} aria-label={n.label} className="net-node pointer-events-auto">
          <circle cx={n.x} cy={n.y} r="44" className="net-glow fill-navy stroke-signal" strokeWidth="3" />
          <circle cx={n.x} cy={n.y} r="52" className="node-live fill-none stroke-signal" strokeWidth="1.5" style={{ animationDelay: `${i * 0.3}s` }} />
          <text x={n.x} y={n.y + 6} textAnchor="middle" className="fill-mist" fontSize="17" fontWeight="700">{n.label}</text>
        </a>
      ))}
    </svg>
  );
}
