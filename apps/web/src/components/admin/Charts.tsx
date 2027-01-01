// Small SVG charts for the staff dashboard. Every figure is also written out in text, so nothing depends on colour or sight.
const colours: Record<string, string> = {
  signal: "rgb(var(--c-signal))", volt: "rgb(var(--c-volt))", success: "rgb(var(--c-success))",
  warning: "rgb(var(--c-warn))", danger: "rgb(var(--c-danger))", muted: "rgb(var(--c-mist) / 0.35)",
};
export type Slice = { label: string; value: number; colour: keyof typeof colours };

const Empty = () => <p className="mt-6 rounded-xl border border-dashed border-edge p-6 text-center text-xs text-mist/60">Nothing to chart yet.</p>;

export function Donut({ slices, caption }: { slices: Slice[]; caption: string }) {
  const total = slices.reduce((n, s) => n + s.value, 0);
  if (total === 0) return <Empty />;
  const shown = slices.filter((s) => s.value > 0);
  let before = 0;
  return (
    <div className="mt-4 flex flex-wrap items-center gap-5">
      <div className="relative h-36 w-36 shrink-0">
        <svg viewBox="0 0 42 42" aria-hidden="true" className="h-full w-full -rotate-90">
          {shown.map((s, i) => {
            const share = (s.value / total) * 100;
            const offset = -before;
            before += share;
            return <circle key={s.label} cx="21" cy="21" r="16" pathLength={100} fill="none" strokeWidth="6" className="draw transition-[stroke-width] hover:[stroke-width:8]" style={{ stroke: colours[s.colour], strokeDasharray: `${Math.max(share - (shown.length > 1 ? 0.8 : 0), 0.5)} 100`, strokeDashoffset: offset, animationDelay: `${i * 120}ms` }}><title>{`${s.label}: ${s.value}`}</title></circle>;
          })}
        </svg>
        <p className="absolute inset-0 grid place-content-center text-center"><span className="font-display text-2xl font-semibold">{total}</span><span className="text-xs text-mist/60">{caption}</span></p>
      </div>
      <ul className="min-w-[8rem] flex-1 space-y-1 text-sm">
        {shown.map((s) => (
          <li key={s.label} className="flex items-center gap-2">
            <span aria-hidden="true" className="h-2.5 w-2.5 rounded-sm" style={{ background: colours[s.colour] }} />
            <span className="capitalize">{s.label}</span>
            <span className="ml-auto tabular-nums text-mist/70">{s.value}</span>
            <span className="w-10 text-right text-xs tabular-nums text-mist/60">{Math.round((s.value / total) * 100)}%</span>
          </li>
        ))}
      </ul>
    </div>
  );
}

export function TrendChart({ points }: { points: { label: string; value: number }[] }) {
  if (points.every((p) => p.value === 0)) return <Empty />;
  const W = 600, H = 180, top = 10;
  const max = Math.max(1, ...points.map((p) => p.value));
  const x = (i: number) => (points.length === 1 ? W / 2 : (i / (points.length - 1)) * W);
  const y = (v: number) => H - (v / max) * (H - top);
  const line = points.map((p, i) => `${i ? "L" : "M"}${x(i).toFixed(1)} ${y(p.value).toFixed(1)}`).join(" ");
  return (
    <figure className="mt-4">
      <div className="flex gap-2">
        <div aria-hidden="true" className="flex h-44 flex-col justify-between text-right text-xs text-mist/60"><span>{max}</span><span>0</span></div>
        <div className="relative h-44 flex-1">
          <svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="none" aria-hidden="true" className="h-full w-full overflow-visible">
            <defs><linearGradient id="trend-fill" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stopColor={colours.signal} stopOpacity="0.45" /><stop offset="1" stopColor={colours.signal} stopOpacity="0" /></linearGradient></defs>
            {[0, 0.5, 1].map((g) => <line key={g} x1="0" x2={W} y1={y(max * g)} y2={y(max * g)} className="stroke-edge" vectorEffect="non-scaling-stroke" />)}
            <path d={`${line} L${x(points.length - 1)} ${H} L${x(0)} ${H} Z`} fill="url(#trend-fill)" className="rise" />
            <path d={line} fill="none" stroke={colours.signal} strokeWidth="2.5" vectorEffect="non-scaling-stroke" className="wipe" />
          </svg>
          {points.map((p, i) => <span key={p.label} title={`Week of ${p.label}: ${p.value}`} className="absolute h-2.5 w-2.5 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-signal bg-ink transition-transform hover:scale-150" style={{ left: `${(x(i) / W) * 100}%`, top: `${(y(p.value) / H) * 100}%` }} />)}
        </div>
      </div>
      <figcaption className="mt-2 flex justify-between pl-6 text-xs text-mist/60"><span>{points[0].label}</span><span>Leads per week</span><span>{points[points.length - 1].label}</span></figcaption>
      <ul className="sr-only">{points.map((p) => <li key={p.label}>Week of {p.label}: {p.value}</li>)}</ul>
    </figure>
  );
}

export function BarList({ rows, colour = "signal" }: { rows: { label: string; value: number; note?: string }[]; colour?: keyof typeof colours }) {
  if (rows.length === 0 || rows.every((r) => r.value === 0)) return <Empty />;
  const max = Math.max(...rows.map((r) => r.value));
  return (
    <ul className="mt-4 space-y-3">
      {rows.map((r, i) => (
        <li key={r.label} className="group text-sm">
          <div className="flex justify-between gap-3"><span className="truncate capitalize">{r.label}</span><span className="tabular-nums text-mist/70">{r.value}{r.note && <span className="ml-2 text-xs text-mist/60">{r.note}</span>}</span></div>
          <div aria-hidden="true" className="mt-1 h-2.5 overflow-hidden rounded-full bg-edge"><div className="grow-right h-full rounded-full transition group-hover:brightness-125" style={{ width: `${(r.value / max) * 100}%`, background: colours[colour], animationDelay: `${i * 90}ms` }} /></div>
        </li>
      ))}
    </ul>
  );
}
