import { Button } from "primereact/button";
import { useAuth } from "react-oidc-context";
import { Navigate } from "react-router";
import { ApiError } from "../api/client";
import { ErrorMessage } from "../api/ErrorMessage";
import { useGetMe } from "../api/generated/identity";
import { AppShell } from "../app/AppShell";
import { Loading } from "../app/RequireAuth";
import { Join } from "./Join";

// "/": what Togglenest is, for visitors. Signed in, the caller joins (once),
// then goes to their first organisation.
export function Start() {
  const auth = useAuth();
  if (auth.isLoading) return <Loading />;
  if (!auth.isAuthenticated) return <Landing />;
  return <SignedIn />;
}

function SignedIn() {
  const me = useGetMe();
  if (me.isPending) return <Loading />;
  if (me.error instanceof ApiError && me.error.code === "not_joined") {
    return (
      <AppShell>
        <Join />
      </AppShell>
    );
  }
  if (me.error) {
    return (
      <AppShell>
        <ErrorMessage error={me.error} doing="load your account" />
      </AppShell>
    );
  }
  const first = me.data.organisations[0];
  if (!first) {
    return (
      <AppShell>
        <p>You're not in any organisation yet, so there's no nest to show you.</p>
      </AppShell>
    );
  }
  return <Navigate to={`/organisations/${first.id}`} replace />;
}

function Landing() {
  const auth = useAuth();
  return (
    <main className="flex min-h-dvh items-center justify-center bg-paper px-4 text-ink">
      <section className="flex max-w-xl flex-col items-start gap-5">
        <h1 className="flex items-center gap-3 text-4xl font-semibold text-teal-800">
          <img src="/favicon.svg" alt="" width={44} height={44} />
          Togglenest
        </h1>
        <p className="text-lg text-stone-700">
          Feature flags for OpenFeature. If a feature isn't ready, keep it in the nest. When it's ready to hatch,
          switch it on in each environment, without a deploy. Your apps ask with any OpenFeature SDK.
        </p>
        <p className="text-stone-600">Open source: use the hosted service, or run your own.</p>
        <Button label="Sign in" icon="pi pi-sign-in" onClick={() => void auth.signinRedirect()} />
      </section>
    </main>
  );
}
