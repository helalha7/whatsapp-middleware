import "server-only";

import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { cache } from "react";
import { apiJSON, APIError } from "./api";
import type { Account, Role } from "./types";

export const sessionCookie = "wm_session";

export function dashboardPath(role: Role) {
  return role === "platform_admin" ? "/admin/tenants" : "/inbox";
}

async function readToken() {
  return (await cookies()).get(sessionCookie)?.value;
}

export function readAccount(token: string) {
  return apiJSON<Account>("/v1/accounts/me", undefined, token);
}

export const currentAccount = cache(async () => {
  const token = await readToken();
  if (!token) return null;

  try {
    return await readAccount(token);
  } catch (error) {
    if (error instanceof APIError && error.status === 401) return null;
    throw error;
  }
});

export async function requireAccount(role?: Role) {
  const account = await currentAccount();
  if (!account) redirect("/login");
  if (role && account.role !== role) redirect(dashboardPath(account.role));
  return account;
}

export async function sessionJSON<T>(path: string): Promise<T> {
  const token = await readToken();
  if (!token) redirect("/login");

  try {
    return await apiJSON<T>(path, undefined, token);
  } catch (error) {
    if (error instanceof APIError && error.status === 401) redirect("/login");
    throw error;
  }
}
