import "../admin-styles.css";
import type { Metadata } from "next";
import type { ReactNode } from "react";
import { redirect } from "next/navigation";
import { AdminShell } from "./admin-shell";
import { NoAccess } from "./no-access";
import { sectionsFor } from "./staff";
import { getStaffSession } from "./staff-session";

export const metadata: Metadata = {
  title: "Paneli i administrimit",
  robots: { index: false, follow: false },
};

export default async function AdminLayout({ children }: { children: ReactNode }) {
  const gate = await getStaffSession();
  if (gate.state === "anonymous") redirect("/login?next=/admin");
  if (gate.state === "unavailable") return <NoAccess unavailable />;
  if (gate.state === "customer") return <NoAccess />;
  if (gate.state === "mfa") return <NoAccess mfa />;
  return (
    <AdminShell role={gate.role} email={gate.email} displayName={gate.displayName} sections={sectionsFor(gate.role)}>
      {children}
    </AdminShell>
  );
}
