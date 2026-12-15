import { Button } from "primereact/button";
import type { ReactNode } from "react";
import { useAuth } from "react-oidc-context";
import { Link, NavLink } from "react-router";
import { useGetMe } from "../api/generated/identity";

// The frame around every signed-in page: the name, the caller's
// organisations, invite codes for operators, and log out.
export function AppShell({ children }: { children: ReactNode }) {
  const auth = useAuth();
  // Pages load the account themselves and say if that fails: mounting the
  // shell mustn't retry it, or a page showing that error would loop.
  const me = useGetMe({ query: { enabled: auth.isAuthenticated, retryOnMount: false } });
  const account = me.data;

  return (
    <div className="flex min-h-dvh flex-col bg-paper text-ink">
      <header className="border-b border-teal-100 bg-white px-4 py-3">
        <div className="mx-auto flex max-w-5xl items-center justify-between gap-4">
          <Link to="/" className="flex items-center gap-2 text-lg font-semibold text-teal-800">
            <img src="/favicon.svg" alt="" width={28} height={28} />
            Togglenest
          </Link>
          <div className="flex items-center gap-3">
            <span className="hidden text-sm text-stone-600 sm:inline">{account?.displayName}</span>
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
      {account && (
        <nav aria-label="Main" className="border-b border-teal-100 bg-white/60 px-4">
          <ul className="mx-auto flex max-w-5xl gap-6">
            {account.organisations.map((org) => (
              <MainLink key={org.id} to={`/organisations/${org.id}`} label={org.name} />
            ))}
            {account.operator && <MainLink to="/invite-codes" label="Invite codes" />}
          </ul>
        </nav>
      )}
      <main className="mx-auto w-full max-w-5xl flex-1 px-4 py-8">{children}</main>
    </div>
  );
}

function MainLink({ to, label }: { to: string; label: string }) {
  return (
    <li>
      <NavLink
        to={to}
        className={({ isActive }) =>
          `inline-block border-b-2 py-3 text-sm ${isActive ? "border-teal-600 text-ink" : "border-transparent text-stone-600 hover:text-ink"}`
        }
      >
        {label}
      </NavLink>
    </li>
  );
}
