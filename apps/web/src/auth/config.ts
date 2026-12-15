import type { AuthProviderProps } from "react-oidc-context";

// Standard OpenID Connect (authorization code + PKCE), so the same code works
// with mock-oidc locally, Cognito on the hosted service, or any provider a
// self-hosted deployment uses (ADR 0006).
export const oidcAuthority: string = import.meta.env.VITE_OIDC_AUTHORITY ?? "http://localhost:8190/default";
export const oidcClientId: string = import.meta.env.VITE_OIDC_CLIENT_ID ?? "togglenest-web";

export const authConfig: AuthProviderProps = {
  authority: oidcAuthority,
  client_id: oidcClientId,
  redirect_uri: `${window.location.origin}/`,
  scope: "openid profile email",
  // Remove ?code=...&state=... from the address bar after signing in
  onSigninCallback: () => {
    window.history.replaceState({}, document.title, window.location.pathname);
  },
};
