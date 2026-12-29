"use client";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { adminSend, message } from "@/lib/admin/request";
import { inputCls } from "@/components/admin/ui";

export type Course = { id: string; slug: string; title: string; summary: string; description: string; objectives: string[]; format: string; priceLabel: string; instructorName: string; instructorBio: string; status: string; priceKes: number; lessons: { id: string; title: string; questions: { id: string; prompt: string }[] }[]; sessions: { id: string; startsAt: string; location: string }[] };
export type Student = { id: string; courseId: string; course: string; email: string; done: number; total: number; attended: number; held: number; certificate: { id: string; number: string } | null };
export type Registration = { id: string; reference: string; course: string; startsAt: string | null; fullName: string; email: string; organisation: string; seats: number; message: string; status: string; paid: boolean };

const btn = "rounded-full bg-signal px-5 py-2 text-sm font-medium text-ink disabled:opacity-60";
const small = "rounded-full border border-edge px-3 py-1 text-xs disabled:opacity-60";
const card = "rounded-2xl border border-edge p-5";
const when = (iso: string) => new Intl.DateTimeFormat("en-GB", { dateStyle: "medium", timeStyle: "short", timeZone: "Africa/Nairobi" }).format(new Date(iso));
type Send = (method: "POST" | "PATCH" | "DELETE", path: string, body?: unknown) => Promise<boolean>;

function CourseForm({ course, send }: { course?: Course; send: Send }) {
  const text = (name: keyof Course, label: string, required = false) => (
    <label className="block">{label}<input name={name} required={required} defaultValue={course ? String(course[name]) : ""} className={inputCls} /></label>
  );
  return (
    <form className="mt-3 max-w-xl space-y-3 text-sm" onSubmit={async (e) => {
      e.preventDefault();
      const form = e.currentTarget;
      const v = Object.fromEntries(new FormData(form)) as Record<string, string>;
      const ok = await send(course ? "PATCH" : "POST", course ? `/academy/courses/${course.id}` : "/academy/courses", { ...v, priceKes: Number(v.priceKes), objectives: v.objectives.split("\n").map((s) => s.trim()).filter(Boolean) });
      if (ok && !course) form.reset();
    }}>
      {text("title", "Title", true)}
      {text("slug", "Web address (lowercase and hyphens)", true)}
      {text("summary", "Summary", true)}
      <label className="block">Description<textarea name="description" rows={3} defaultValue={course?.description} className={inputCls} /></label>
      <label className="block">Learning objectives, one per line<textarea name="objectives" rows={3} defaultValue={course?.objectives.join("\n")} className={inputCls} /></label>
      <label className="block">Format<select name="format" defaultValue={course?.format ?? "online"} className={inputCls}><option value="corporate">Corporate</option><option value="online">Online</option><option value="in_person">In person</option><option value="workshop">Workshop</option></select></label>
      {text("priceLabel", "Price, as you want it shown")}
      <label className="block">Price per place in KES (0 = not payable online)<input name="priceKes" type="number" min={0} defaultValue={course?.priceKes ?? 0} className={inputCls} /></label>
      {text("instructorName", "Instructor")}
      {text("instructorBio", "About the instructor")}
      <label className="block">Status<select name="status" defaultValue={course?.status ?? "draft"} className={inputCls}><option value="draft">Draft</option><option value="published">Published</option><option value="archived">Archived</option></select></label>
      <button className={btn}>{course ? "Save course" : "Add course"}</button>
    </form>
  );
}

export function AcademyAdmin({ courses, registrations, students }: { courses: Course[] | null; registrations: Registration[] | null; students: Student[] | null }) {
  const router = useRouter();
  const [error, setError] = useState("");
  const send: Send = async (method, path, body) => {
    setError("");
    try {
      const r = await adminSend(method, path, body);
      if (!r) return false;
      if (!r.ok) setError(Object.values(r.json.error?.fields ?? {})[0] ?? message(r, "That did not work."));
      else router.refresh();
      return r.ok;
    } catch { setError("Could not reach the server."); return false; }
  };
  return (
    <div className="space-y-12">
      <h1 className="font-display text-3xl font-semibold">Academy</h1>
      {error && <p role="alert" className="sticky top-2 rounded-lg border border-edge bg-navy p-3 text-sm text-danger">{error}</p>}
      {registrations && <section aria-labelledby="regs">
        <h2 id="regs" className="font-display text-xl font-semibold">Registrations ({registrations.length})</h2>
        <ul className="mt-4 space-y-3">
          {registrations.map((g) => (
            <li key={g.id} className={card}>
              <p className="font-semibold">{g.fullName}, {g.seats} {g.seats === 1 ? "place" : "places"}{g.paid && " (paid)"}</p>
              <p className="text-sm">{g.course}{g.startsAt && `, ${when(g.startsAt)}`}</p>
              <p className="text-xs text-mist/70">{g.reference}, {g.email}{g.organisation && `, ${g.organisation}`}</p>
              {g.message && <p className="mt-2 whitespace-pre-line text-sm">{g.message}</p>}
              <div className="mt-3 flex flex-wrap items-center gap-3">
                <label className="text-xs">Status <select value={g.status} onChange={(e) => void send("PATCH", `/academy/registrations/${g.id}`, { status: e.target.value })} className="rounded border border-edge bg-navy p-1">{["new", "confirmed", "waitlisted", "cancelled"].map((s) => <option key={s}>{s}</option>)}</select></label>
                <button type="button" className={small} aria-label={`Delete ${g.reference}`} onClick={() => { if (window.confirm(`Permanently delete registration ${g.reference}?`)) void send("DELETE", `/academy/registrations/${g.id}`); }}>Delete</button>
              </div>
            </li>
          ))}
        </ul>
        <p className="mt-2 text-xs text-mist/70">Changing a status does not email the person.</p>
      </section>}
      {students && <section aria-labelledby="students">
        <h2 id="students" className="font-display text-xl font-semibold">Students ({students.length})</h2>
        <ul className="mt-3 space-y-2 text-sm">{students.map((s) => <li key={s.id}>{s.email}, {s.course}: {s.done} of {s.total} lessons <form className="my-1 inline-flex flex-wrap items-center gap-2" onSubmit={(e) => { e.preventDefault(); const v = new FormData(e.currentTarget); void send("PATCH", `/academy/enrolments/${s.id}/attendance`, { attended: Number(v.get("attended")), held: Number(v.get("held")) }); }}>
          <label>Attended <input name="attended" type="number" min={0} max={500} defaultValue={s.attended} className="w-16 rounded border border-edge bg-navy p-1" /></label>
          <label>of classes held <input name="held" type="number" min={0} max={500} defaultValue={s.held} className="w-16 rounded border border-edge bg-navy p-1" /></label>
          <button className={small} aria-label={`Save attendance for ${s.email} on ${s.course}`}>Save</button>
        </form>{" "}
        {s.certificate ? <><a className="underline" href={`/certificates/${s.certificate.number}`}>Certificate</a> <button type="button" className={small} onClick={() => { if (window.confirm("Revoke this certificate?")) void send("POST", `/academy/certificates/${s.certificate!.id}/revoke`, {}); }}>Revoke</button></>
          : s.total > 0 && s.done === s.total && s.held > 0 && s.attended * 4 >= s.held * 3 && <form className="inline-flex flex-wrap items-center gap-2" onSubmit={(e) => { e.preventDefault(); void send("POST", `/academy/enrolments/${s.id}/certificate`, { fullName: new FormData(e.currentTarget).get("fullName") }); }}>
            <label>Name on certificate <input name="fullName" required className="rounded border border-edge bg-navy p-1" /></label><button className={small}>Approve certificate</button>
          </form>}{" "}<button type="button" className={small} aria-label={`Unenrol ${s.email} from ${s.course}`} onClick={() => { if (window.confirm("Unenrol? Their progress is deleted.")) void send("DELETE", `/academy/enrolments/${s.id}`); }}>Unenrol</button></li>)}</ul>
        {courses && <form className="mt-3 flex flex-wrap items-end gap-3 text-sm" onSubmit={async (e) => {
          e.preventDefault(); const f = e.currentTarget; const v = new FormData(f);
          if (await send("POST", `/academy/courses/${v.get("course")}/students`, { email: v.get("email") })) f.reset();
        }}>
          <label>Course to enrol on<select name="course" required className={inputCls}>{courses.map((c) => <option key={c.id} value={c.id}>{c.title}</option>)}</select></label>
          <label>Student email<input type="email" name="email" required className={inputCls} /></label>
          <button className={small}>Enrol</button>
        </form>}
      </section>}
      {courses && <section aria-labelledby="courses">
        <h2 id="courses" className="font-display text-xl font-semibold">Courses</h2>
        {courses.map((c) => (
          <div key={c.id} className={`${card} mt-4`}>
            <h3 className="font-semibold">{c.title} ({c.status})</h3>
            <ul className="mt-2 text-sm">{c.sessions.map((s) => <li key={s.id} className="mb-1">{when(s.startsAt)} {s.location} <button type="button" className={small} aria-label={`Remove date ${when(s.startsAt)}`} onClick={() => { if (window.confirm("Remove this date?")) void send("DELETE", `/academy/sessions/${s.id}`); }}>Remove</button></li>)}</ul>
            <form className="mt-3 flex flex-wrap items-end gap-3 text-sm" onSubmit={async (e) => {
              e.preventDefault();
              const f = e.currentTarget; const v = new FormData(f);
              // The field has no time zone; dates are entered in Nairobi time (UTC+3, no daylight saving).
              if (await send("POST", `/academy/courses/${c.id}/sessions`, { startsAt: `${v.get("at")}:00+03:00`, location: v.get("location") })) f.reset();
            }}>
              <label>Date and time (Nairobi)<input type="datetime-local" name="at" required className={inputCls} /></label>
              <label>Location<input name="location" className={inputCls} /></label>
              <button className={small}>Add date</button>
            </form>
            <h4 className="mt-4 text-sm font-semibold">Lessons</h4>
            <ol className="mt-1 list-decimal pl-5 text-sm">{c.lessons.map((l) => <li key={l.id} className="mb-1">{l.title} <button type="button" className={small} aria-label={`Delete lesson ${l.title}`} onClick={() => { if (window.confirm("Delete this lesson?")) void send("DELETE", `/academy/lessons/${l.id}`); }}>Delete</button>
              <ul className="list-disc pl-4">{l.questions.map((q) => <li key={q.id}>{q.prompt} <button type="button" className={small} aria-label={`Delete question ${q.prompt}`} onClick={() => void send("DELETE", `/academy/questions/${q.id}`)}>Delete</button></li>)}</ul>
              <details><summary className="cursor-pointer">Add question to {l.title}</summary>
                <form className="mt-2 max-w-xl space-y-2" onSubmit={async (e) => {
                  e.preventDefault(); const f = e.currentTarget; const v = new FormData(f);
                  const options = String(v.get("options")).split("\n").map((s) => s.trim()).filter(Boolean);
                  if (await send("POST", `/academy/lessons/${l.id}/questions`, { prompt: v.get("prompt"), options, correct: Number(v.get("correct")) - 1 })) f.reset();
                }}>
                  <label className="block">Question<input name="prompt" required className={inputCls} /></label>
                  <label className="block">Answers, one per line (2 to 6)<textarea name="options" required rows={4} className={inputCls} /></label>
                  <label className="block">Number of the right answer<input name="correct" type="number" min={1} max={6} required className={inputCls} /></label>
                  <button className={small}>Save question</button>
                </form>
              </details>
            </li>)}</ol>
            <details className="mt-2"><summary className="cursor-pointer text-sm">Add lesson</summary>
              <form className="mt-2 max-w-xl space-y-2 text-sm" onSubmit={async (e) => { e.preventDefault(); const f = e.currentTarget; if (await send("POST", `/academy/courses/${c.id}/lessons`, Object.fromEntries(new FormData(f)))) f.reset(); }}>
                <label className="block">Module (optional)<input name="module" maxLength={120} className={inputCls} /></label>
                <label className="block">Download link (optional, https)<input name="resourceUrl" type="url" maxLength={500} className={inputCls} /></label>
                <label className="block">Lesson title<input name="title" required maxLength={200} className={inputCls} /></label>
                <label className="block">Lesson text<textarea name="body" required rows={6} className={inputCls} /></label>
                <button className={small}>Save lesson</button>
              </form>
            </details>
            <details className="mt-3"><summary className="cursor-pointer text-sm">Edit course</summary><CourseForm course={c} send={send} /></details>
          </div>
        ))}
        <details className="mt-6"><summary className="cursor-pointer font-semibold">New course</summary><CourseForm send={send} /></details>
      </section>}
    </div>
  );
}
