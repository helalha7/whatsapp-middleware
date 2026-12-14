import { redirect } from "next/navigation";
import { dashboardPath, requireAccount } from "@/lib/session";

export default async function Home() {
  const account = await requireAccount();
  redirect(dashboardPath(account.role));
}
