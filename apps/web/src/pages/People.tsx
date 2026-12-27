import { useQueryClient } from "@tanstack/react-query";
import { Button } from "primereact/button";
import { InputText } from "primereact/inputtext";
import { useState, type FormEvent } from "react";
import { Link, useNavigate, useParams } from "react-router";
import { ErrorMessage } from "../api/ErrorMessage";
import {
  getGetMeQueryKey,
  getListMembersQueryKey,
  getListTeamInvitesQueryKey,
  Role,
  useChangeMember,
  useCreateTeamInvite,
  useGetMe,
  useListMembers,
  useListTeamInvites,
  useRemoveMember,
  useWithdrawTeamInvite,
  type Member,
  type TeamInvite,
} from "../api/generated/identity";
import { Loading } from "../app/RequireAuth";
import { SuspendedOrganisation } from "../app/Suspended";

const field = "rounded-md border border-line bg-white p-2";

// Who's in an organisation (ADR 0028). Members see each other and can leave;
// owners also invite people, change roles and remove people.
export function People() {
  const { organisationId = "" } = useParams();
  const me = useGetMe();
  const members = useListMembers(organisationId);
  const org = me.data?.organisations.find((o) => o.id === organisationId);
  const owner = members.data?.items.find((m) => m.you)?.role === "owner";

  return (
    <section className="flex flex-col gap-8">
      <div className="flex flex-col gap-1">
        <h1 className="text-3xl">People{org && ` in ${org.name}`}</h1>
        <p className="text-ink-soft">
          Everyone here can change the organisation's projects, flags and SDK keys. Owners can also invite people,
          change roles and remove people.
        </p>
        <Link to={`/organisations/${organisationId}`} className="self-start text-link underline">
          Back to projects
        </Link>
      </div>
      <SuspendedOrganisation organisationId={organisationId} />
      {members.isPending ? (
        <Loading label="Loading people" />
      ) : members.error ? (
        <ErrorMessage error={members.error} doing="load the people" />
      ) : (
        <Members organisationId={organisationId} members={members.data.items} owner={owner} />
      )}
      {owner && <Invites organisationId={organisationId} />}
    </section>
  );
}

function Members({ organisationId, members, owner }: { organisationId: string; members: Member[]; owner: boolean }) {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const refresh = () => {
    void queryClient.invalidateQueries({ queryKey: getListMembersQueryKey(organisationId) });
    // An owner going withdraws the invites that are waiting.
    void queryClient.invalidateQueries({ queryKey: getListTeamInvitesQueryKey(organisationId) });
    // Roles are part of the account too.
    return queryClient.invalidateQueries({ queryKey: getGetMeQueryKey() });
  };
  const change = useChangeMember({ mutation: { onSuccess: refresh } });
  const remove = useRemoveMember({
    mutation: {
      onSuccess: async (_, { memberId }) => {
        if (!members.find((m) => m.id === memberId)?.you) return refresh();
        // The account first, so the start page doesn't send them back here.
        await queryClient.invalidateQueries({ queryKey: getGetMeQueryKey() });
        await navigate("/");
      },
    },
  });
  const onlyOwner = members.filter((m) => m.role === "owner").length === 1;

  const confirmRemove = (m: Member) => {
    const question = m.you
      ? "Leave this organisation? You'll need a new invite to come back."
      : `Remove ${m.displayName}? They'll lose access straight away. SDK keys keep working, so revoke any they could have copied.`;
    if (window.confirm(question)) remove.mutate({ organisationId, memberId: m.id });
  };

  return (
    <div className="flex flex-col gap-3">
      <ul className="flex flex-col divide-y divide-line" aria-label="People">
        {members.map((m) => {
          const stuck = m.role === "owner" && onlyOwner;
          return (
            <li key={m.id} className="flex flex-wrap items-center justify-between gap-4 py-3">
              <div>
                <span className="font-medium">{m.displayName}</span>
                {m.you && <span className="text-ink-soft"> (you)</span>}
                <span className="block text-sm text-ink-soft">
                  Since {new Date(m.joinedAt).toLocaleDateString("en-GB")}
                  {m.madeOwnerByOperatorAt &&
                    ` · made an owner by Togglenest's operators on ${new Date(m.madeOwnerByOperatorAt).toLocaleDateString("en-GB")}`}
                </span>
              </div>
              <div className="flex items-center gap-3">
                {owner ? (
                  <select
                    aria-label={`Role for ${m.displayName}`}
                    value={m.role}
                    disabled={stuck || change.isPending}
                    onChange={(e) =>
                      change.mutate({ organisationId, memberId: m.id, data: { role: e.target.value as Role } })
                    }
                    className={field}
                  >
                    <RoleOptions />
                  </select>
                ) : (
                  <span className="text-sm">{roleNames[m.role]}</span>
                )}
                {(owner || m.you) && (
                  <Button
                    label={m.you ? "Leave" : "Remove"}
                    size="small"
                    severity="danger"
                    outlined
                    disabled={stuck}
                    loading={remove.isPending && remove.variables.memberId === m.id}
                    aria-label={m.you ? "Leave" : `Remove ${m.displayName}`}
                    onClick={() => confirmRemove(m)}
                  />
                )}
              </div>
            </li>
          );
        })}
      </ul>
      {owner && onlyOwner && (
        <small className="text-ink-soft">
          An organisation always has an owner. Make someone else an owner before the only one leaves.
        </small>
      )}
      {change.error && <ErrorMessage error={change.error} doing="change the role" />}
      {remove.error && <ErrorMessage error={remove.error} doing="remove them" />}
    </div>
  );
}

const roleNames: Record<Role, string> = { member: "Member", owner: "Owner" };

function RoleOptions() {
  return (
    <>
      <option value={Role.member}>{roleNames.member}</option>
      <option value={Role.owner}>{roleNames.owner}</option>
    </>
  );
}

function Invites({ organisationId }: { organisationId: string }) {
  const queryClient = useQueryClient();
  const refresh = () => queryClient.invalidateQueries({ queryKey: getListTeamInvitesQueryKey(organisationId) });
  const invites = useListTeamInvites(organisationId);
  const withdraw = useWithdrawTeamInvite({ mutation: { onSuccess: refresh } });

  return (
    <div className="flex flex-col gap-4 border-t border-line pt-6">
      <h2 className="text-xl">Invite a teammate</h2>
      <NewInvite organisationId={organisationId} onCreated={() => void refresh()} />
      {invites.isPending ? (
        <Loading label="Loading invites" />
      ) : invites.error ? (
        <ErrorMessage error={invites.error} doing="load the invites" />
      ) : (
        invites.data.items.length > 0 && (
          <>
            <h3 className="font-medium">Waiting to be used</h3>
            <ul className="flex flex-col divide-y divide-line" aria-label="Invites waiting">
              {invites.data.items.map((i) => (
                <li key={i.id} className="flex flex-wrap items-center justify-between gap-4 py-3">
                  <div>
                    <code className="font-mono font-semibold">{i.code}</code>
                    <span className="block text-sm text-ink-soft">{describe(i)}</span>
                  </div>
                  <Button
                    label="Withdraw"
                    size="small"
                    severity="danger"
                    outlined
                    aria-label={`Withdraw ${i.note ?? i.code}`}
                    onClick={() => withdraw.mutate({ organisationId, inviteId: i.id })}
                  />
                </li>
              ))}
            </ul>
          </>
        )
      )}
      {withdraw.error && <ErrorMessage error={withdraw.error} doing="withdraw the invite" />}
    </div>
  );
}

function describe(i: TeamInvite): string {
  return [i.note, roleNames[i.role], `expires ${new Date(i.expiresAt).toLocaleDateString("en-GB")}`]
    .filter(Boolean)
    .join(" · ");
}

function NewInvite({ organisationId, onCreated }: { organisationId: string; onCreated: () => void }) {
  const [note, setNote] = useState("");
  const [role, setRole] = useState<Role>(Role.member);
  const create = useCreateTeamInvite({
    mutation: {
      onSuccess: () => {
        setNote("");
        onCreated();
      },
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    create.mutate({ organisationId, data: { role, ...(note.trim() && { note: note.trim() }) } });
  };
  return (
    <form onSubmit={submit} className="flex flex-col gap-2">
      <p className="text-sm text-ink-soft">
        Make a code and send it to them. It works once, within 7 days, and lets them join Togglenest too if they
        haven't already.
      </p>
      <div className="flex flex-wrap gap-2">
        <InputText
          aria-label="Who it's for"
          placeholder="Who it's for (optional)"
          value={note}
          onChange={(e) => setNote(e.target.value)}
          maxLength={200}
        />
        <select aria-label="Role" value={role} onChange={(e) => setRole(e.target.value as Role)} className={field}>
          <RoleOptions />
        </select>
        <Button type="submit" label="Make an invite" icon="pi pi-user-plus" loading={create.isPending} />
      </div>
      {create.data && (
        <p role="status">
          Send them this code: <code className="font-mono font-semibold">{create.data.code}</code>
        </p>
      )}
      {create.error && <ErrorMessage error={create.error} doing="make the invite" />}
    </form>
  );
}
