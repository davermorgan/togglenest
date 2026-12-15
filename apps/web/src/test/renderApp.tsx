import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render } from "@testing-library/react";
import { PrimeReactProvider } from "primereact/api";
import { RouterProvider } from "react-router";
import { createTestRouter } from "../routes";

/**
 * Renders the whole app at `path`, with a fresh query cache. Mock
 * react-oidc-context's useAuth in the test file to choose who's signed in.
 */
export function renderApp(path: string) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  const router = createTestRouter(path);
  const result = render(
    <PrimeReactProvider>
      <QueryClientProvider client={queryClient}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    </PrimeReactProvider>,
  );
  return { ...result, router, queryClient };
}

/** What useAuth returns for someone signed in. */
export const signedIn = {
  isLoading: false,
  isAuthenticated: true,
  user: { profile: { sub: "00000000-0000-4000-8000-000000000002", name: "Sam Rivera" } },
  removeUser: () => Promise.resolve(),
  signinRedirect: () => Promise.resolve(),
};

export const signedOut = { ...signedIn, isAuthenticated: false, user: undefined };
