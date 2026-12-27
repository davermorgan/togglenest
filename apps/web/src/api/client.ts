import { User } from "oidc-client-ts";
import { oidcAuthority, oidcClientId } from "../auth/config";
import type { Problem } from "./generated/identity";

// The fetch wrapper every generated API client calls (orval's mutator, see
// orval.config.ts). It adds the signed-in user's access token, which the
// gateway checks (ADR 0006), and turns error responses into ApiError.

export interface RequestConfig {
  url: string;
  method: string;
  params?: object | undefined;
  data?: unknown;
  headers?: Record<string, string> | undefined;
  signal?: AbortSignal | undefined;
}

/** An error response from the API. `problem` is set when the body is Problem Details. */
export class ApiError extends Error {
  readonly status: number;
  readonly problem: Problem | undefined;

  constructor(status: number, problem: Problem | undefined, message: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.problem = problem;
  }

  /** The Problem's stable code, e.g. `version_conflict`. */
  get code(): string | undefined {
    return this.problem?.code;
  }
}

/** The access token oidc-client-ts stored when the user signed in, if any. */
export function accessToken(): string | undefined {
  const key = `oidc.user:${oidcAuthority}:${oidcClientId}`;
  const stored = window.sessionStorage.getItem(key);
  if (!stored) return undefined;
  const user = User.fromStorageString(stored);
  return user.expired ? undefined : user.access_token;
}

// The API is on /api of the page's own origin (ADR 0009).
function fullUrl(path: string, params: object | undefined): string {
  const url = new URL(path, window.location.origin);
  for (const [name, value] of Object.entries(params ?? {})) {
    if (value === undefined || value === null) continue;
    // Arrays repeat the parameter (`?tag=a&tag=b`): the specs' form, explode style.
    if (Array.isArray(value)) for (const v of value) url.searchParams.append(name, String(v));
    else url.searchParams.set(name, String(value));
  }
  return url.toString();
}

export async function apiFetch<T>(config: RequestConfig): Promise<T> {
  const headers = new Headers(config.headers);
  headers.set("Accept", "application/json, application/problem+json");
  const token = accessToken();
  if (token) headers.set("Authorization", `Bearer ${token}`);

  const init: RequestInit = { method: config.method, headers };
  if (config.signal) init.signal = config.signal;
  if (config.data !== undefined) {
    headers.set("Content-Type", "application/json");
    init.body = JSON.stringify(config.data);
  }

  const response = await fetch(fullUrl(config.url, config.params), init);
  const text = await response.text();
  // null, not undefined, for a 204: a query can't answer undefined.
  const body: unknown = text ? JSON.parse(text) : null;

  if (!response.ok) {
    // Problem Details from a service, or the gateway's {"message": "..."}.
    const problem = isProblem(body) ? body : undefined;
    const message =
      problem?.title ??
      (isMessage(body) ? body.message : undefined) ??
      `Request failed (${response.status})`;
    throw new ApiError(response.status, problem, message);
  }
  return body as T;
}

function isProblem(body: unknown): body is Problem {
  return typeof body === "object" && body !== null && "code" in body && "status" in body;
}

function isMessage(body: unknown): body is { message: string } {
  return typeof body === "object" && body !== null && typeof (body as { message?: unknown }).message === "string";
}
