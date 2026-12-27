import { Button } from "primereact/button";
import { useAuth } from "react-oidc-context";
import { Link, Navigate } from "react-router";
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
        <p>
          You're not in any organisation, so there's no nest to show you. Ask a teammate for an invite, then{" "}
          <Link to="/join-team" className="text-link underline">
            join their team
          </Link>
          .
        </p>
      </AppShell>
    );
  }
  return <Navigate to={`/organisations/${first.id}`} replace />;
}

function Landing() {
  const auth = useAuth();
  return (
    <main className="flex min-h-dvh items-center justify-center bg-sky px-4 text-ink">
      <section className="flex max-w-xl flex-col items-start gap-6">
        <h1>
          <img src="/logo.svg" alt="Togglenest" width={260} height={48} />
        </h1>
        <p className="font-display text-4xl leading-none font-extrabold tracking-tight sm:text-5xl">
          Keep it in the nest until it’s ready to hatch.
        </p>
        <p className="text-lg">
          Feature flags for OpenFeature. If a feature isn't ready, keep it in the nest. When it's ready to hatch,
          switch it on in each environment, without a deploy. Your apps ask with any OpenFeature SDK.
        </p>
        <p className="text-ink-soft">Open source: use the hosted service, or run your own.</p>
        <Button label="Sign in" icon="pi pi-sign-in" onClick={() => void auth.signinRedirect()} />
      </section>
    </main>
  );
}
