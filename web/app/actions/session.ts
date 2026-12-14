"use server";

import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { apiJSON, APIError, apiRequest } from "@/lib/api";
import { dashboardPath, readAccount, sessionCookie } from "@/lib/session";
import type { Account } from "@/lib/types";

type LoginState = { error?: string };

export async function signIn(_: LoginState, formData: FormData): Promise<LoginState> {
  const username = formData.get("username");
  const password = formData.get("password");
  if (typeof username !== "string" || !username.trim() || typeof password !== "string" || !password) {
    return { error: "Enter your username and password." };
  }

  let session: { token: string; expires_at: string };
  try {
    session = await apiJSON<typeof session>("/v1/tokens", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ username: username.trim(), password }),
    });
  } catch (error) {
    if (error instanceof APIError && error.status === 401) {
      return { error: "That username or password is incorrect." };
    }
    return { error: "Could not sign in. Try again in a moment." };
  }

  let account: Account;
  try {
    account = await readAccount(session.token);
  } catch {
    return { error: "Could not load your account. Try signing in again." };
  }
  (await cookies()).set(sessionCookie, session.token, {
    httpOnly: true,
    secure: process.env.NODE_ENV === "production",
    sameSite: "lax",
    path: "/",
    expires: new Date(session.expires_at),
  });
  redirect(dashboardPath(account.role));
}

export async function signOut() {
  const jar = await cookies();
  const token = jar.get(sessionCookie)?.value;
  let revoked = true;
  if (token) {
    try {
      await apiRequest("/v1/tokens/current", { method: "DELETE" }, token);
    } catch (error) {
      revoked = error instanceof APIError && error.status === 401;
    }
  }
  jar.delete(sessionCookie);
  redirect(revoked ? "/login" : "/login?notice=local-signout");
}
