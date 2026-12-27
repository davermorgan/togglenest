import { Link, useSearchParams } from "react-router";
import { ErrorMessage } from "../api/ErrorMessage";
import { useListOperatorActionsInfinite as useFlagsActions } from "../api/generated/flags";
import {
  useGetAnyAccount,
  useListOperatorActionsInfinite as useIdentityActions,
  type OperatorAction,
  type OperatorActionTarget,
} from "../api/generated/identity";
import { Loading } from "../app/RequireAuth";
import { accountPath } from "./Accounts";
import { More } from "./Finder";

const did: { [action: string]: string } = {
  invite_code_created: "Made an invite code",
  invite_code_revoked: "Revoked an invite code",
  owner_made: "Made a member an owner",
  sdk_key_revoked: "Revoked an SDK key",
  account_suspended: "Suspended an account",
  account_lifted: "Lifted an account's suspension",
  account_removed: "Removed an account",
  organisation_suspended: "Suspended an organisation",
  organisation_lifted: "Lifted an organisation's suspension",
  organisation_removed: "Removed an organisation",
  notice_created: "Posted a notice",
  notice_changed: "Changed a notice",
  notice_ended: "Ended a notice",
  limits_changed: "Changed an organisation's limits",
};

const pages = {
  // Things done in other sections since should show.
  query: { staleTime: 0, getNextPageParam: (last: { nextCursor: string | null }) => last.nextCursor ?? undefined },
};

// What operators have done (ADR 0029). Nothing here can be changed. Each
// service keeps its own, so there's a list for each.
export function Record() {
  const [params] = useSearchParams();
  const keys = params.get("of") === "sdk-keys";
  const tab = (to: string, label: string, current: boolean) => (
    <Link to={to} aria-current={current ? "page" : undefined} className={current ? "font-semibold" : "text-link underline"}>
      {label}
    </Link>
  );
  return (
    <section className="flex flex-col gap-6">
      <h1 className="text-3xl">Record</h1>
      <p className="text-sm text-ink-soft">What operators have done, newest first. Each is kept for a year.</p>
      <nav aria-label="Record of" className="flex gap-4">
        {tab("/admin/record", "People and invitations", !keys)}
        {tab("/admin/record?of=sdk-keys", "Projects, SDK keys and limits", keys)}
      </nav>
      {keys ? <FlagsActions /> : <IdentityActions />}
    </section>
  );
}

function IdentityActions() {
  return <Actions actions={useIdentityActions({ limit: 50 }, pages)} />;
}

function FlagsActions() {
  return <Actions actions={useFlagsActions({ limit: 50 }, pages)} />;
}

interface ActionList {
  data: { pages: { items: OperatorAction[] }[] } | undefined;
  error: Error | null;
  isPending: boolean;
  hasNextPage: boolean;
  isFetchingNextPage: boolean;
  fetchNextPage: () => unknown;
}

function Actions({ actions }: { actions: ActionList }) {
  const items = actions.data?.pages.flatMap((p) => p.items) ?? [];
  return (
    <>
      {actions.isPending ? (
        <Loading label="Loading the record" />
      ) : actions.error ? (
        <ErrorMessage error={actions.error} doing="load the record" />
      ) : items.length === 0 ? (
        <p>Nothing yet.</p>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full text-left text-sm">
            <thead>
              <tr className="border-b border-line">
                {["When", "Who", "What", "To", "Why"].map((h) => (
                  <th key={h} className="py-2 pr-4 font-medium">
                    {h}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {items.map((a) => (
                <tr key={a.id} className="border-b border-line">
                  <td className="whitespace-nowrap py-2 pr-4">
                    <time dateTime={a.at}>
                      {new Date(a.at).toLocaleString("en-GB", { dateStyle: "medium", timeStyle: "short" })}
                    </time>
                  </td>
                  <td className="py-2 pr-4">{a.operator.displayName ?? <Name id={a.operator.id} />}</td>
                  <td className="py-2 pr-4">{did[a.action] ?? a.action}</td>
                  <td className="whitespace-nowrap py-2 pr-4 font-mono">
                    <Target {...a.target} />
                  </td>
                  <td className="py-2 pr-4">{a.reason}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <More list={actions} />
    </>
  );
}

// Flags only knows operators by their ID. One without an account has no name.
function Name({ id }: { id: string }) {
  const account = useGetAnyAccount({ id }, { query: { retry: false } });
  return account.data?.displayName ?? id;
}

// A member is "<organisation>/<membership>", and an SDK key
// "<organisation>/<project>/<key>": the organisation's page says more.
function Target({ type, id }: OperatorActionTarget) {
  if (type === "notice") {
    return (
      <Link to="/admin/notices" title={id} className="font-sans text-link underline">
        Notice
      </Link>
    );
  }
  if (type === "account") {
    return (
      <Link to={accountPath(id)} title={id} className="font-sans text-link underline">
        Account
      </Link>
    );
  }
  if (type !== "member" && type !== "sdk_key" && type !== "organisation") return id;
  return (
    <Link to={`/admin/organisations/${id.split("/")[0]}`} title={id} className="font-sans text-link underline">
      Organisation
    </Link>
  );
}
