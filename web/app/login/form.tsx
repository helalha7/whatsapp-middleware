"use client";

import { useActionState } from "react";
import { signIn } from "@/app/actions/session";

export function LoginForm() {
  const [state, submit, pending] = useActionState(signIn, {});

  return (
    <form action={submit} className="login-form">
      <label>
        Username
        <input name="username" autoComplete="username" required />
      </label>
      <label>
        Password
        <input name="password" type="password" autoComplete="current-password" required />
      </label>
      {state.error && <p role="alert" className="error-text">{state.error}</p>}
      <button type="submit" disabled={pending}>{pending ? "Signing in…" : "Sign in"}</button>
    </form>
  );
}
