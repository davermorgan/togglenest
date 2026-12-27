import { useQueryClient } from "@tanstack/react-query";
import { Button } from "primereact/button";
import { InputText } from "primereact/inputtext";
import { useState } from "react";
import { Link, useNavigate, useParams } from "react-router";
import { ErrorMessage } from "../api/ErrorMessage";
import {
  useListAnyFlagsInfinite,
  useListAnyProjectsInfinite,
  useListAnySdkKeys,
  type Project,
} from "../api/generated/flags";
import {
  getGetAnyOrganisationQueryKey,
  useFindOrganisationsInfinite,
  useGetAnyOrganisation,
  useLiftOrganisation,
  useMakeOwner,
  useRemoveOrganisation,
  useSuspendOrganisation,
  type FoundMember,
  type FoundOrganisationDetail,
} from "../api/generated/identity";
import { Loading } from "../app/RequireAuth";
import { accountPath } from "./Accounts";
import { day, Found, SearchBox, useSearch } from "./Finder";
import { Limits } from "./Limits";
import { over, Standing } from "./Standing";

const pages = {
  query: { getNextPageParam: (last: { nextCursor: string | null }) => last.nextCursor ?? undefined },
};

export function Organisations() {
  const search = useSearch();
  const found = useFindOrganisationsInfinite({ limit: 50, ...(search && { search }) }, pages);
  return (
    <section className="flex flex-col gap-6">
      <h1 className="text-3xl">Organisations</h1>
      <SearchBox key={search} label="Start of a name, or an ID" />
      <Found
        list={found}
        what="organisations"
        row={(o) => (
          <li key={o.id} className="py-3">
            <Link to={`/admin/organisations/${o.id}`} className="font-medium text-link underline">
              {o.name}
            </Link>
            <span className="block text-sm text-ink-soft">Made {day(o.createdAt)}</span>
          </li>
        )}
      />
    </section>
  );
}

// One organisation: who's in it, and its projects, flags and SDK keys to look
// at but not change. They're the customer's.
export function Organisation() {
  const { organisationId = "" } = useParams();
  const org = useGetAnyOrganisation(organisationId);
  const projects = useListAnyProjectsInfinite({ organisationId, limit: 50 }, pages);
  if (org.isPending) return <Loading label="Loading the organisation" />;
  if (org.error) return <ErrorMessage error={org.error} doing="load the organisation" />;
  return (
    <section className="flex flex-col gap-6">
      <div>
        <h1 className="text-3xl">{org.data.name}</h1>
        <p className="text-sm text-ink-soft">
          Made {day(org.data.createdAt)} · <span className="break-all font-mono">{org.data.id}</span>
        </p>
      </div>
      <h2 className="text-xl">People</h2>
      <ul className="flex flex-col divide-y divide-line" aria-label="Members">
        {org.data.members.map((m) => (
          <Member key={m.id} organisationId={organisationId} member={m} />
        ))}
      </ul>
      <h2 className="text-xl">Projects</h2>
      <Found list={projects} what="projects" row={(p) => <ProjectView key={p.id} project={p} />} />
      <Limits organisationId={organisationId} />
      <Link to={`/admin/notices?organisation=${organisationId}`} className="self-start text-link underline">
        Post a notice to them
      </Link>
      <OrganisationStanding organisation={org.data} />
    </section>
  );
}

function OrganisationStanding({ organisation: o }: { organisation: FoundOrganisationDetail }) {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const set = (changed: FoundOrganisationDetail) =>
    queryClient.setQueryData(getGetAnyOrganisationQueryKey(o.id), changed);
  const suspend = useSuspendOrganisation({ mutation: { onSuccess: set } });
  const lift = useLiftOrganisation({ mutation: { onSuccess: set } });
  const remove = useRemoveOrganisation({
    mutation: {
      onSuccess: async () => {
        await navigate("/admin/organisations");
        void queryClient.invalidateQueries();
      },
      onError: () =>
        void queryClient.invalidateQueries({
          queryKey: getGetAnyOrganisationQueryKey(o.id),
        }),
    },
  });
  const organisationId = o.id;
  return (
    <Standing
      name={o.name}
      suspended={o.suspended}
      removing={o.removing}
      suspend={over(suspend, (data: { reason: string; until?: string }) => ({
        organisationId,
        data,
      }))}
      lift={over(lift, (data: { reason: string }) => ({
        organisationId,
        data,
      }))}
      remove={over(remove, (data: { reason: string }) => ({
        organisationId,
        data,
      }))}
      whatSuspendingDoes="Nobody in it can change anything, and they see your reason. Apps using its SDK keys keep getting its flags as they are now: to cut one off, revoke its key."
      whatRemovingDoes="Its projects, flags and SDK keys all go: apps using them stop getting flags at once, and fall back to the defaults in their code. The people in it keep their accounts."
    />
  );
}

function Member({ organisationId, member }: { organisationId: string; member: FoundMember }) {
  const queryClient = useQueryClient();
  const [open, setOpen] = useState(false);
  const [reason, setReason] = useState("");
  const make = useMakeOwner({
    mutation: {
      onSuccess: (o) => {
        queryClient.setQueryData(getGetAnyOrganisationQueryKey(organisationId), o);
        setOpen(false);
      },
    },
  });
  return (
    <li className="flex flex-col gap-3 py-3">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <Link to={accountPath(member.accountId)} className="font-medium text-link underline">
            {member.displayName}
          </Link>
          <span className="block text-sm text-ink-soft">
            {member.role === "owner" ? "Owner" : "Member"} · since {day(member.joinedAt)}
          </span>
        </div>
        {member.role !== "owner" && !open && (
          <Button
            label="Make an owner"
            aria-label={`Make ${member.displayName} an owner`}
            size="small"
            outlined
            onClick={() => setOpen(true)}
          />
        )}
      </div>
      {open && (
        <form
          className="flex flex-col gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            make.mutate({ organisationId, data: { memberId: member.id, reason: reason.trim() } });
          }}
        >
          <p className="text-sm text-ink-soft">
            They'll be able to invite and remove people, other owners included. The organisation will see that an
            operator did this; the reason is only for the record.
          </p>
          <div className="flex flex-wrap gap-2">
            <InputText
              aria-label="Reason"
              placeholder="Why"
              required
              pattern=".*\S.*"
              maxLength={500}
              value={reason}
              onChange={(e) => setReason(e.target.value)}
              className="w-80 max-w-full"
            />
            <Button type="submit" label={`Make ${member.displayName} an owner`} loading={make.isPending} />
            <Button type="button" label="Cancel" text onClick={() => setOpen(false)} />
          </div>
          {make.error && <ErrorMessage error={make.error} doing="make them an owner" />}
        </form>
      )}
    </li>
  );
}

function ProjectView({ project }: { project: Project }) {
  const [open, setOpen] = useState(false);
  return (
    <li className="flex flex-col gap-3 py-3">
      <button
        type="button"
        aria-expanded={open}
        className="self-start font-medium text-link underline"
        onClick={() => setOpen(!open)}
      >
        {project.name}
      </button>
      {open && <Inside project={project} />}
    </li>
  );
}

function Inside({ project }: { project: Project }) {
  const flags = useListAnyFlagsInfinite(project.id, { limit: 50 }, pages);
  const keys = useListAnySdkKeys(project.id);
  const names = new Map(project.environments.map((e) => [e.key, e.name]));
  const envName = (key: string) => names.get(key) ?? key;
  return (
    <div className="flex flex-col gap-3 border-l-2 border-line pl-4">
      <h3 className="font-medium">Flags</h3>
      <Found
        list={flags}
        what="flags"
        row={(f) => (
          <li key={f.key} className="py-2 text-sm">
            <span className="font-mono">{f.key}</span>
            <span className="block text-ink-soft">
              {f.type} · {f.enabledIn.length > 0 ? `on in ${f.enabledIn.map(envName).join(", ")}` : "off everywhere"} ·
              changed {day(f.updatedAt)}
            </span>
          </li>
        )}
      />
      <h3 className="font-medium">SDK keys</h3>
      {keys.isPending ? (
        <Loading label="Loading SDK keys" />
      ) : keys.error ? (
        <ErrorMessage error={keys.error} doing="load the SDK keys" />
      ) : keys.data.items.length === 0 ? (
        <p className="text-ink-soft">No SDK keys.</p>
      ) : (
        <ul className="flex flex-col divide-y divide-line" aria-label="SDK keys">
          {keys.data.items.map((k) => (
            <li key={k.id} className="py-2 text-sm">
              {k.name}
              <span className="block text-ink-soft">
                {envName(k.environment)} · <span className="font-mono">{k.hint}…</span> · made {day(k.createdAt)} ·{" "}
                {k.lastUsedAt ? `last used ${day(k.lastUsedAt)}` : "never used"}
                {k.revoked && ` · revoked ${day(k.revoked.at)}`}
              </span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
