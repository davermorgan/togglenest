import type { User } from "oidc-client-ts";
import type { AuthProviderProps } from "react-oidc-context";

// Standard OpenID Connect (authorization code + PKCE), so the same code works
// with mock-oidc locally, Cognito on the hosted service, or any provider a
// self-hosted deployment uses (ADR 0006).
export const oidcAuthority: string = import.meta.env.VITE_OIDC_AUTHORITY ?? "http://localhost:8190/default";
export const oidcClientId: string = import.meta.env.VITE_OIDC_CLIENT_ID ?? "togglenest-web";

/** The page on this site to go back to, if signing in started from one (`state.returnTo`). */
export function returnPath(user: User | undefined): string | undefined {
  const to = (user?.state as { returnTo?: unknown } | null | undefined)?.returnTo;
  if (typeof to !== "string") return undefined;
  const url = new URL(to, window.location.origin);
  return url.origin === window.location.origin && to.startsWith("/") ? url.pathname : undefined;
}

export const authConfig: AuthProviderProps = {
  authority: oidcAuthority,
  client_id: oidcClientId,
  redirect_uri: `${window.location.origin}/`,
  scope: "openid profile email",
  // Remove ?code=...&state=... from the address bar after signing in
  onSigninCallback: (user) => {
    const path = returnPath(user);
    if (path) {
      window.location.replace(path);
      return;
    }
    window.history.replaceState({}, document.title, window.location.pathname);
  },
};
