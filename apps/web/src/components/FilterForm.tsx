import Link from "next/link";

type Field = { name: string; label: string; value?: string; options: { value: string; label: string }[] } | { name: string; label: string; value?: string; search: true };

// A plain GET form: filters work without JavaScript and every result is a shareable URL.
export function FilterForm({ action, fields }: { action: string; fields: Field[] }) {
  const input = "mt-1 w-full rounded-lg border border-edge bg-navy px-3 py-2 text-sm text-white";
  const active = fields.some((f) => f.value);
  return (
    <form action={action} method="get" role="search" className="mb-8 grid gap-4 rounded-2xl border border-edge bg-navy/40 p-4 sm:grid-cols-2 lg:grid-cols-4">
      {fields.map((f) => (
        <div key={f.name} className="text-sm">
          <label htmlFor={`f-${f.name}`}>{f.label}</label>
          {"search" in f ? (
            <input id={`f-${f.name}`} name={f.name} type="search" defaultValue={f.value} maxLength={100} className={input} />
          ) : (
            <select id={`f-${f.name}`} name={f.name} defaultValue={f.value ?? ""} className={input}>
              <option value="">All</option>
              {f.options.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
            </select>
          )}
        </div>
      ))}
      <div className="flex items-end gap-3">
        <button className="rounded-full bg-signal px-5 py-2 text-sm font-medium text-ink hover:bg-white">Apply</button>
        {active && <Link href={action} className="text-sm text-mist/70 hover:text-white">Clear</Link>}
      </div>
    </form>
  );
}
