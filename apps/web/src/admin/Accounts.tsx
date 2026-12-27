import { useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate, useSearchParams } from "react-router";
import { ErrorMessage } from "../api/ErrorMessage";
import {
  getGetAnyAccountQueryKey,
  useFindAccountsInfinite,
  useGetAnyAccount,
  useLiftAccount,
  useRemoveAccount,
  useSuspendAccount,
  type FoundAccountDetail,
} from "../api/generated/identity";
import { Loading } from "../app/RequireAuth";
import { day, Found, SearchBox, useSearch } from "./Finder";
import { over, Standing } from "./Standing";

/** Where an account's page is. Its ID can hold any character, so it's not in the path. */
export const accountPath = (id: string) => `/admin/people/account?${new URLSearchParams({ id }).toString()}`;

// Everyone who has joined (ADR 0029).
export function Accounts() {
  const search = useSearch();
  const found = useFindAccountsInfinite(
    { limit: 50, ...(search && { search }) },
    { query: { getNextPageParam: (last) => last.nextCursor ?? undefined } },
  );
  return (
    <section className="flex flex-col gap-6">
      <h1 className="text-3xl">People</h1>
      <p className="text-sm text-ink-soft">
        Togglenest doesn't hold email addresses. If that's all you have, look it up with your sign-in provider and
        search for the ID (<code>sub</code>) it gives.
      </p>
      <SearchBox key={search} label="Start of a name, or an ID" />
      <Found
        list={found}
        what="people"
        row={(a) => (
          <li key={a.id} className="py-3">
            <Link to={accountPath(a.id)} className="font-medium text-link underline">
              {a.displayName}
            </Link>
            <span className="block text-sm text-ink-soft">Joined {day(a.createdAt)}</span>
          </li>
        )}
      />
    </section>
  );
}

export function Account() {
  const id = useSearchParams()[0].get("id") ?? "";
  const account = useGetAnyAccount({ id });
  if (account.isPending) return <Loading label="Loading the account" />;
  if (account.error) return <ErrorMessage error={account.error} doing="load the account" />;
  const a = account.data;
  return (
    <section className="flex flex-col gap-6">
      <h1 className="text-3xl">{a.displayName}</h1>
      <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2 text-sm">
        <dt className="font-medium">ID</dt>
        <dd className="break-all font-mono">{a.id}</dd>
        <dt className="font-medium">Joined</dt>
        <dd>{day(a.createdAt)}</dd>
        <dt className="font-medium">Invite code</dt>
        <dd>
          {a.inviteCode ? (
            <>
              <span className="font-mono">{a.inviteCode.code}</span>
              {a.inviteCode.note && ` · ${a.inviteCode.note}`}
            </>
          ) : (
            "None, or a team's invite"
          )}
        </dd>
        {a.operator && (
          <>
            <dt className="font-medium">Operator</dt>
            <dd>Yes</dd>
          </>
        )}
      </dl>
      <h2 className="text-xl">Organisations</h2>
      {a.organisations.length === 0 ? (
        <p className="text-ink-soft">Not in any.</p>
      ) : (
        <ul className="flex flex-col divide-y divide-line">
          {a.organisations.map((o) => (
            <li key={o.id} className="py-3">
              <Link to={`/admin/organisations/${o.id}`} className="font-medium text-link underline">
                {o.name}
              </Link>
              <span className="block text-sm text-ink-soft">{o.role === "owner" ? "Owner" : "Member"}</span>
            </li>
          ))}
        </ul>
      )}
      {!a.operator && <AccountStanding account={a} />}
    </section>
  );
}

function AccountStanding({ account: a }: { account: FoundAccountDetail }) {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const set = (changed: FoundAccountDetail) =>
    queryClient.setQueryData(getGetAnyAccountQueryKey({ id: a.id }), changed);
  const suspend = useSuspendAccount({ mutation: { onSuccess: set } });
  const lift = useLiftAccount({ mutation: { onSuccess: set } });
  const remove = useRemoveAccount({
    mutation: {
      onSuccess: async () => {
        await navigate("/admin/people");
        // Lists, their organisations and codes: all may have named them.
        void queryClient.invalidateQueries();
      },
      // It may have been locked part of the way.
      onError: () =>
        void queryClient.invalidateQueries({
          queryKey: getGetAnyAccountQueryKey({ id: a.id }),
        }),
    },
  });
  const { id } = a;
  return (
    <Standing
      name={a.displayName}
      suspended={a.suspended}
      removing={a.removing}
      suspend={over(suspend, (data: { reason: string; until?: string }) => ({
        data: { id, ...data },
      }))}
      lift={over(lift, (data: { reason: string }) => ({
        data: { id, ...data },
      }))}
      remove={over(remove, (data: { reason: string }) => ({
        data: { id, ...data },
      }))}
      whatSuspendingDoes="They can't use the web app or the management API, and see your reason instead. They stay in their organisations, whose other members and apps carry on."
      whatRemovingDoes="Their account goes, and so does any organisation only they are in, with its projects, flags and SDK keys: apps using those stop getting flags at once, and fall back to the defaults in their code. Their sign-in with your provider isn't touched, so delete that there too. To keep someone out, suspend them instead: once removed, they can join again if they're let in."
    />
  );
}
