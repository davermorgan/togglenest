import { Button } from "primereact/button";
import type { ReactNode } from "react";
import { useAuth } from "react-oidc-context";
import { Link, NavLink } from "react-router";
import { useGetMe } from "../api/generated/identity";
import { Notices } from "./Notices";
import { SuspendedAccount } from "./Suspended";

// The frame around every signed-in page: the name, the caller's
// organisations, joining another, the admin console for operators, and log out.
export function AppShell({ children }: { children: ReactNode }) {
  const auth = useAuth();
  // Pages load the account themselves and say if that fails: mounting the
  // shell mustn't retry it, or a page showing that error would loop.
  const me = useGetMe({ query: { enabled: auth.isAuthenticated, retryOnMount: false } });
  const account = me.data;

  return (
    <div className="flex min-h-dvh flex-col bg-paper text-ink">
      <header className="bg-sky px-4 py-4">
        <div className="mx-auto flex max-w-5xl items-center justify-between gap-4">
          <Link to="/" className="rounded-full">
            <img src="/logo.svg" alt="Togglenest" width={162} height={30} />
          </Link>
          <div className="flex items-center gap-3">
            <span className="hidden text-sm font-semibold sm:inline">{account?.displayName}</span>
            <Button
              label="Log out"
              icon="pi pi-sign-out"
              size="small"
              outlined
              onClick={() => void auth.removeUser()}
            />
          </div>
        </div>
      </header>
      {account && !account.suspended && (
        <nav aria-label="Main" className="border-b border-line bg-white px-4">
          <ul className="mx-auto flex max-w-5xl flex-wrap gap-x-6">
            {account.organisations.map((org) => (
              <MainLink key={org.id} to={`/organisations/${org.id}`} label={org.name} />
            ))}
            <MainLink to="/join-team" label="Join a team" />
            {account.operator && <MainLink to="/admin" label="Admin console" />}
          </ul>
        </nav>
      )}
      <main className="mx-auto w-full max-w-5xl flex-1 px-4 py-8">
        {account?.suspended ? (
          <SuspendedAccount suspended={account.suspended} />
        ) : (
          <>
            {auth.isAuthenticated && <Notices />}
            {children}
          </>
        )}
      </main>
    </div>
  );
}

function MainLink({ to, label }: { to: string; label: string }) {
  return (
    <li>
      <NavLink
        to={to}
        className={({ isActive }) =>
          `inline-block border-b-[3px] py-3 text-sm font-semibold ${isActive ? "border-beak text-ink" : "border-transparent text-ink-soft hover:text-ink"}`
        }
      >
        {label}
      </NavLink>
    </li>
  );
}
