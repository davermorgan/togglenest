import { Button } from "primereact/button";
import { Message } from "primereact/message";
import { useAuth } from "react-oidc-context";
import { Link, NavLink, Route, Routes, useLocation } from "react-router";
import { ApiError } from "../api/client";
import { ErrorMessage } from "../api/ErrorMessage";
import { useCheckOperator, useGetDeployment } from "../api/generated/identity";
import { Loading } from "../app/RequireAuth";
import { NotFound } from "../pages/NotFound";
import { sections } from "./sections";

// The admin console (ADR 0029), downloaded only by operators who open it.
// It asks identity first, as an operator may have to sign in more strongly.
export default function Console() {
  const check = useCheckOperator();
  if (check.isPending) return <Loading label="Opening the admin console" />;
  if (check.error) {
    const { error } = check;
    if (error instanceof ApiError && error.code === "step_up_required") {
      return <StepUp acrValues={error.problem?.acrValues} />;
    }
    return <ErrorMessage error={error} doing="open the admin console" />;
  }
  return (
    <div className="flex flex-col gap-8">
      <nav aria-label="Admin console">
        <ul className="flex flex-wrap gap-x-6 gap-y-2 text-sm">
          <SectionLink to="/admin" label="Admin console" />
          {sections.map((s) => (
            <SectionLink key={s.path} to={`/admin/${s.path}`} label={s.label} />
          ))}
        </ul>
      </nav>
      <Routes>
        <Route index element={<Home />} />
        {sections.map(({ path, Page, detail }) => (
          <Route key={path} path={path}>
            <Route index element={<Page />} />
            {detail && <Route path={detail.path} element={<detail.Page />} />}
          </Route>
        ))}
        <Route path="*" element={<NotFound />} />
      </Routes>
    </div>
  );
}

function SectionLink({ to, label }: { to: string; label: string }) {
  return (
    <li>
      <NavLink
        to={to}
        end={to === "/admin"}
        className={({ isActive }) => (isActive ? "font-semibold text-ink" : "text-link underline")}
      >
        {label}
      </NavLink>
    </li>
  );
}

function Home() {
  const deployment = useGetDeployment();
  return (
    <section className="flex flex-col gap-6">
      <h1 className="text-3xl">Admin console</h1>
      <ul className="grid gap-4 sm:grid-cols-2">
        {sections.map((s) => (
          <li key={s.path} className="rounded-lg border border-line bg-white p-4">
            <Link to={`/admin/${s.path}`} className="font-semibold text-link underline">
              {s.label}
            </Link>
            <p className="text-sm text-ink-soft">{s.about}</p>
          </li>
        ))}
      </ul>
      {deployment.data && (
        <p className="text-sm text-ink-soft">
          {deployment.data.signUp === "invite" ? "Joining takes an invite code." : "Anyone can join."} An organisation
          can have up to {deployment.data.maxMembers} people. Both are set in the deployment's configuration.
        </p>
      )}
      {deployment.error && <ErrorMessage error={deployment.error} doing="load the settings" />}
    </section>
  );
}

// A button rather than going straight there: if the provider can't sign them
// in any more strongly, they come back here instead of going round in circles.
function StepUp({ acrValues }: { acrValues: string | undefined }) {
  const auth = useAuth();
  const { pathname } = useLocation();
  return (
    <div className="flex flex-col items-start gap-3">
      <h1 className="text-3xl">Admin console</h1>
      <Message severity="info" text="Operators sign in with an extra step, such as a passkey or a code." />
      <Button
        label="Sign in again"
        icon="pi pi-lock"
        onClick={() =>
          void auth.signinRedirect({ ...(acrValues && { acr_values: acrValues }), state: { returnTo: pathname } })
        }
      />
    </div>
  );
}
