import { ProgressSpinner } from "primereact/progressspinner";
import { useAuth } from "react-oidc-context";
import { Navigate, Outlet } from "react-router";
import { AppShell } from "./AppShell";

/** A spinner while something loads. */
export function Loading({ label = "Loading" }: { label?: string }) {
  return (
    <div className="flex justify-center py-16">
      <ProgressSpinner style={{ width: "2.5rem", height: "2.5rem" }} strokeWidth="4" aria-label={label} />
    </div>
  );
}

// Signed-in pages. Anyone else goes to "/", to sign in.
export function RequireAuth() {
  const auth = useAuth();
  if (auth.isLoading) return <Loading />;
  if (!auth.isAuthenticated) return <Navigate to="/" replace />;
  return (
    <AppShell>
      <Outlet />
    </AppShell>
  );
}
