import { redirect } from "next/navigation";
import { currentAccount, dashboardPath } from "@/lib/session";
import { LoginForm } from "./form";

export default async function Login({ searchParams }: {
  searchParams: Promise<{ notice?: string | string[] }>;
}) {
  const account = await currentAccount();
  if (account) redirect(dashboardPath(account.role));
  const { notice } = await searchParams;

  return (
    <main className="login-screen">
      <section className="panel login-panel">
        <p className="brand">WhatsApp Middleware</p>
        <h1>Sign in</h1>
        <p className="muted">Use your tenant owner or platform admin account.</p>
        {notice === "local-signout" && (
          <p role="status" className="notice">Signed out on this device. The API could not revoke the token.</p>
        )}
        <LoginForm />
      </section>
    </main>
  );
}
