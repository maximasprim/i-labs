import type { Metadata } from "next";
import { adminFetch } from "@/lib/admin/api";
import { Forbidden, Unavailable } from "@/components/admin/ui";
import { AcademyAdmin, type Course, type Registration, type Student } from "./AcademyAdmin";

export const metadata: Metadata = { title: "Academy" };
export const dynamic = "force-dynamic";

export default async function Academy() {
  const [c, g, st] = await Promise.all([adminFetch<Course[]>("/academy/courses"), adminFetch<Registration[]>("/academy/registrations"), adminFetch<Student[]>("/academy/students")]);
  // Editors see courses, sales see registrations; owners and admins see both.
  if (c.status === "forbidden" && g.status === "forbidden") return <Forbidden />;
  if (c.status !== "ok" && g.status !== "ok") return <Unavailable />;
  return <AcademyAdmin courses={c.status === "ok" ? c.data : null} registrations={g.status === "ok" ? g.data : null} students={st.status === "ok" ? st.data : null} />;
}
