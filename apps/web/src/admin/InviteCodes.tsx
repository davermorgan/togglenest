import { useQueries, useQueryClient } from "@tanstack/react-query";
import { Button } from "primereact/button";
import { InputNumber } from "primereact/inputnumber";
import { InputText } from "primereact/inputtext";
import { useState, type FormEvent } from "react";
import { Link, useSearchParams } from "react-router";
import { ErrorMessage } from "../api/ErrorMessage";
import { getGetUsageQueryOptions } from "../api/generated/flags";
import {
  getGetJoinedQueryKey,
  getListInviteCodesInfiniteQueryKey,
  InviteCodeState,
  useCreateInviteCodes,
  useGetJoined,
  useListInviteCodesInfinite,
  useRevokeInviteCode,
  type InviteCode,
} from "../api/generated/identity";
import { accountPath } from "./Accounts";
import { day, Found } from "./Finder";

const states: Record<InviteCodeState, string> = {
  unused: "Unused",
  used: "Used",
  expired: "Expired",
  revoked: "Revoked",
};

function useRefresh() {
  const queryClient = useQueryClient();
  return () => {
    // Every filter's list: the key without its parameters.
    void queryClient.invalidateQueries({ queryKey: getListInviteCodesInfiniteQueryKey() });
    void queryClient.invalidateQueries({ queryKey: getGetJoinedQueryKey() });
  };
}

// Running a private beta (ADR 0006, ADR 0029): make codes, each letting one
// person join, and see who did and what they went on to make.
export function InviteCodes() {
  const [params, setParams] = useSearchParams();
  const note = params.get("note") ?? "";
  const state = Object.values(InviteCodeState).find((s) => s === params.get("state"));
  const codes = useListInviteCodesInfinite(
    { limit: 50, ...(note && { note }), ...(state && { state }) },
    { query: { getNextPageParam: (last) => last.nextCursor ?? undefined } },
  );
  return (
    <section className="flex flex-col gap-6">
      <h1 className="text-3xl">Invite codes</h1>
      <NewInviteCodes />
      <Filters
        key={params.toString()}
        note={note}
        state={state}
        onChange={(n, s) => setParams({ ...(n && { note: n }), ...(s && { state: s }) })}
      />
      <Funnel note={note} />
      <Found list={codes} what="invite codes" row={(c) => <Code key={c.code} code={c} />} />
    </section>
  );
}

export function status(c: InviteCode, now = new Date()): string {
  if (c.usedAt) return `Used ${day(c.usedAt)}`;
  if (c.revokedAt) return `Revoked ${day(c.revokedAt)}`;
  if (new Date(c.expiresAt) <= now) return "Expired";
  return `Expires ${day(c.expiresAt)}`;
}

function Code({ code: c }: { code: InviteCode }) {
  const refresh = useRefresh();
  const [open, setOpen] = useState(false);
  const [reason, setReason] = useState("");
  const revoke = useRevokeInviteCode({
    mutation: {
      onSuccess: () => {
        setOpen(false);
        refresh();
      },
    },
  });
  const unused = !c.usedAt && !c.revokedAt && new Date(c.expiresAt) > new Date();
  return (
    <li className="flex flex-col gap-3 py-3">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <code className="font-mono font-semibold">{c.code}</code>
          {c.note && ` · ${c.note}`}
          <span className="block text-sm text-ink-soft">
            {status(c)}
            {c.usedBy && (
              <>
                {" by "}
                <Link to={accountPath(c.usedBy.id)} className="text-link underline">
                  {c.usedBy.displayName}
                </Link>
              </>
            )}
          </span>
        </div>
        {unused && !open && (
          <Button
            label="Revoke"
            aria-label={`Revoke ${c.code}`}
            size="small"
            severity="danger"
            outlined
            onClick={() => setOpen(true)}
          />
        )}
      </div>
      {open && (
        <form
          className="flex flex-wrap gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            revoke.mutate({ data: { code: c.code, reason: reason.trim() } });
          }}
        >
          <InputText
            aria-label="Reason"
            placeholder="Why, for the record"
            required
            pattern=".*\S.*"
            maxLength={500}
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            className="w-80 max-w-full"
          />
          <Button type="submit" label="Revoke it" severity="danger" loading={revoke.isPending} />
          <Button type="button" label="Cancel" text onClick={() => setOpen(false)} />
        </form>
      )}
      {revoke.error && <ErrorMessage error={revoke.error} doing="revoke the code" />}
    </li>
  );
}

function Filters(props: {
  note: string;
  state: InviteCodeState | undefined;
  onChange: (note: string, state: InviteCodeState | undefined) => void;
}) {
  const [note, setNote] = useState(props.note);
  return (
    <form
      role="search"
      className="flex flex-wrap gap-2 border-t border-line pt-6"
      onSubmit={(e) => {
        e.preventDefault();
        props.onChange(note.trim(), props.state);
      }}
    >
      <InputText
        aria-label="Start of the note"
        placeholder="Start of the note"
        value={note}
        onChange={(e) => setNote(e.target.value)}
        maxLength={200}
      />
      <select
        aria-label="State"
        className="rounded-md border border-line bg-white p-2"
        value={props.state ?? ""}
        onChange={(e) => props.onChange(note.trim(), Object.values(InviteCodeState).find((s) => s === e.target.value))}
      >
        <option value="">Any state</option>
        {Object.values(InviteCodeState).map((s) => (
          <option key={s} value={s}>
            {states[s]}
          </option>
        ))}
      </select>
      <Button type="submit" label="Filter" outlined />
    </form>
  );
}

/** The most organisations the flags API counts at once. */
const batch = 100;

// Whether invitations turn into use. The two services each count what's
// theirs, and this adds them up (ADR 0029).
function Funnel({ note }: { note: string }) {
  const joined = useGetJoined(note ? { note } : undefined);
  const ids = joined.data?.organisationIds ?? [];
  const batches = Array.from({ length: Math.ceil(ids.length / batch) }, (_, i) => ids.slice(i * batch, (i + 1) * batch));
  const usage = useQueries({ queries: batches.map((organisationId) => getGetUsageQueryOptions({ organisationId })) });
  const failed = joined.error ?? usage.find((u) => u.error)?.error;
  if (failed) return <ErrorMessage error={failed} doing="count who joined" />;
  if (!joined.data || usage.some((u) => u.isPending)) return null;
  const sum = (of: "withProject" | "withSdkKey" | "evaluating") => usage.reduce((n, u) => n + (u.data?.[of] ?? 0), 0);
  const steps = [
    ["Codes made", joined.data.codes],
    ["Joined", joined.data.joined],
    ["Made a project", sum("withProject")],
    ["Made an SDK key", sum("withSdkKey")],
    ["Used it in an app", sum("evaluating")],
  ] as const;
  return (
    <div className="flex flex-col gap-2">
      <dl aria-label="Who joined" className="grid grid-cols-2 gap-4 sm:grid-cols-5">
        {steps.map(([name, n]) => (
          <div key={name} className="rounded-lg border border-line bg-white p-4">
            <dt className="text-sm text-ink-soft">{name}</dt>
            <dd className="text-2xl font-semibold">{n}</dd>
          </div>
        ))}
      </dl>
      <small className="text-ink-soft">
        {note ? `For notes starting “${note}”. ` : ""}Projects, SDK keys and apps count the organisation each person got when
        they joined, not teams they joined later
        {joined.data.joined > 1000 ? ", for the latest 1,000 people" : ""}.
      </small>
    </div>
  );
}

function NewInviteCodes() {
  const refresh = useRefresh();
  const [note, setNote] = useState("");
  const [days, setDays] = useState<number | null>(14);
  const [count, setCount] = useState<number | null>(1);
  const create = useCreateInviteCodes({
    mutation: {
      onSuccess: () => {
        setNote("");
        setCount(1);
        refresh();
      },
    },
  });
  const made = create.data?.items ?? [];
  const submit = (e: FormEvent) => {
    e.preventDefault();
    create.mutate({
      data: { count: count ?? 1, ...(note.trim() && { note: note.trim() }), ...(days && { expiresInDays: days }) },
    });
  };
  return (
    <form onSubmit={submit} className="flex flex-col gap-2">
      <div className="flex flex-wrap items-end gap-2">
        <InputText
          aria-label="Note"
          placeholder="Who they're for (optional)"
          value={note}
          onChange={(e) => setNote(e.target.value)}
          maxLength={200}
        />
        <label className="flex flex-col gap-1 text-sm">
          How many
          <InputNumber value={count} onValueChange={(e) => setCount(e.value ?? null)} min={1} max={50} />
        </label>
        <label className="flex flex-col gap-1 text-sm">
          Days until they expire
          <InputNumber value={days} onValueChange={(e) => setDays(e.value ?? null)} min={1} max={90} />
        </label>
        <Button type="submit" label="Make codes" icon="pi pi-ticket" loading={create.isPending} />
      </div>
      {made.length > 0 && (
        <div role="status" className="flex flex-col items-start gap-2 rounded-lg border border-line bg-white p-4">
          <p>{made.length === 1 ? "New code:" : `${made.length} new codes:`}</p>
          <ul className="flex flex-wrap gap-x-6 gap-y-1">
            {made.map((c) => (
              <li key={c.code}>
                <code className="font-mono font-semibold">{c.code}</code>
              </li>
            ))}
          </ul>
          <Button
            type="button"
            label={made.length === 1 ? "Copy" : "Copy them all"}
            icon="pi pi-copy"
            size="small"
            outlined
            onClick={() => void navigator.clipboard?.writeText(made.map((c) => c.code).join("\n"))}
          />
        </div>
      )}
      {create.error && <ErrorMessage error={create.error} doing="make the codes" />}
    </form>
  );
}
