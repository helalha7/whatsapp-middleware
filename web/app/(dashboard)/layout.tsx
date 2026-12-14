import Link from "next/link";
import type { ReactNode } from "react";
import { signOut } from "@/app/actions/session";
import { dashboardPath, requireAccount } from "@/lib/session";

export default async function DashboardLayout({ children }: { children: ReactNode }) {
  const account = await requireAccount();

  return (
    <>
      <header className="topbar">
        <Link href={dashboardPath(account.role)} className="brand">WhatsApp Middleware</Link>
        <div className="account">
          <div>
            <strong>{account.username}</strong>
            <span>{account.role === "platform_admin" ? "Platform admin" : "Tenant owner"}</span>
          </div>
          <form action={signOut}><button className="secondary">Sign out</button></form>
        </div>
      </header>
      <main className="workspace">{children}</main>
    </>
  );
}
