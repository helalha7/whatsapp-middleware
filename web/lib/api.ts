import "server-only";

export class APIError extends Error {
  constructor(readonly status: number) {
    super(`Middleware API returned status ${status}`);
  }
}

export async function apiRequest(path: string, options: RequestInit = {}, token?: string) {
  const baseURL = process.env.API_BASE_URL ?? "http://127.0.0.1:8080";
  const headers = new Headers(options.headers);
  headers.set("Accept", "application/json");
  if (token) {
    headers.set("Authorization", `Bearer ${token}`);
  }

  let response: Response;
  try {
    response = await fetch(new URL(path, baseURL), {
      ...options,
      headers,
      cache: "no-store",
      redirect: "error",
      signal: AbortSignal.timeout(10000),
    });
  } catch {
    throw new APIError(503);
  }
  if (!response.ok) {
    throw new APIError(response.status);
  }
  return response;
}

export async function apiJSON<T>(path: string, options?: RequestInit, token?: string): Promise<T> {
  const response = await apiRequest(path, options, token);
  return response.json();
}
