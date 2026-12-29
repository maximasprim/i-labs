import type { Metadata } from "next";
import { adminFetch } from "@/lib/admin/api";
import { Forbidden, Unavailable } from "@/components/admin/ui";
import { HomeForm, type HomeSettings } from "./HomeForm";

export const metadata: Metadata = { title: "Home page" };
export const dynamic = "force-dynamic";

export default async function HomePageSettings() {
  const r = await adminFetch<HomeSettings>("/settings/home");
  if (r.status === "forbidden") return <Forbidden />;
  if (r.status !== "ok") return <Unavailable />;
  return <HomeForm initial={r.data} />;
}
