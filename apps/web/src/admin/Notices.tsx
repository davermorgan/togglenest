import { useQueryClient } from "@tanstack/react-query";
import { Button } from "primereact/button";
import { InputTextarea } from "primereact/inputtextarea";
import { useState } from "react";
import { Link, useSearchParams } from "react-router";
import { ErrorMessage } from "../api/ErrorMessage";
import {
  getListAnyNoticesQueryKey,
  getListNoticesQueryKey,
  useChangeNotice,
  useCreateNotice,
  useEndNotice,
  useGetAnyOrganisation,
  useListAnyNotices,
  type Notice,
  type NoticeLevel,
} from "../api/generated/identity";
import { NoticeBanner } from "../app/Notices";
import { Loading } from "../app/RequireAuth";

function useRefresh() {
  const queryClient = useQueryClient();
  return () => {
    void queryClient.invalidateQueries({ queryKey: getListAnyNoticesQueryKey() });
    // This operator sees them too.
    void queryClient.invalidateQueries({ queryKey: getListNoticesQueryKey() });
  };
}

// Posting notices in the web app (ADR 0033): to everyone or, from an
// organisation's page, to it.
export function Notices() {
  const organisationId = useSearchParams()[0].get("organisation") ?? undefined;
  const notices = useListAnyNotices();
  const refresh = useRefresh();
  const create = useCreateNotice({ mutation: { onSuccess: refresh } });
  return (
    <section className="flex flex-col gap-6">
      <h1 className="text-3xl">Notices</h1>
      <p className="max-w-prose text-ink-soft">
        A banner at the top of the web app, until it ends or someone dismisses it. Write it in British English and
        plainly: what's happening, when, and what they need to do. For good news, the nest is welcome: a new feature has
        hatched. For problems, leave the bird out of it.
      </p>
      <Editor
        // Empty again once it's posted, or it's for someone else.
        key={`${create.data?.id} ${organisationId}`}
        submit="Post it"
        pending={create.isPending}
        error={create.error}
        onSubmit={(content) => create.mutate({ data: { ...content, ...(organisationId && { organisationId }) } })}
      >
        <p>
          For {organisationId ? <OrganisationName id={organisationId} /> : "everyone"}.{" "}
          {organisationId ? (
            <Link to="/admin/notices" className="text-link underline">
              Post to everyone instead
            </Link>
          ) : (
            <span className="text-ink-soft">To post to one organisation, start from its page.</span>
          )}
        </p>
      </Editor>
      <h2 className="text-xl">Posted</h2>
      {notices.isPending ? (
        <Loading label="Loading notices" />
      ) : notices.error ? (
        <ErrorMessage error={notices.error} doing="load the notices" />
      ) : notices.data.items.length === 0 ? (
        <p className="text-ink-soft">None in the last year.</p>
      ) : (
        <ul aria-label="Posted notices" className="flex flex-col divide-y divide-line">
          {notices.data.items.map((n) => (
            <Posted key={n.id} notice={n} />
          ))}
        </ul>
      )}
    </section>
  );
}

function OrganisationName({ id }: { id: string }) {
  const org = useGetAnyOrganisation(id);
  return (
    <Link to={`/admin/organisations/${id}`} className="text-link underline">
      {org.data?.name ?? id}
    </Link>
  );
}

const moment = (at: string) => new Date(at).toLocaleString("en-GB", { dateStyle: "medium", timeStyle: "short" });

function state(n: Notice, now = new Date()): "Ended" | "Not started" | "Showing now" {
  if (new Date(n.endsAt) <= now) return "Ended";
  return new Date(n.startsAt) > now ? "Not started" : "Showing now";
}

function Posted({ notice: n }: { notice: Notice }) {
  const refresh = useRefresh();
  const [editing, setEditing] = useState(false);
  const change = useChangeNotice({
    mutation: {
      onSuccess: () => {
        setEditing(false);
        refresh();
      },
    },
  });
  const end = useEndNotice({ mutation: { onSuccess: refresh } });
  const now = state(n);
  if (editing) {
    return (
      <li className="py-4">
        <Editor
          from={n}
          submit="Save it"
          pending={change.isPending}
          error={change.error}
          onSubmit={(data) => change.mutate({ noticeId: n.id, data })}
          onCancel={() => setEditing(false)}
        />
      </li>
    );
  }
  return (
    <li className="flex flex-col gap-2 py-4">
      <NoticeBanner message={n.message} level={n.level} />
      <div className="flex flex-wrap items-center justify-between gap-2 text-sm">
        <span className="text-ink-soft">
          <strong>{now}</strong> · {moment(n.startsAt)} to {moment(n.endsAt)} ·{" "}
          {n.organisationId ? <OrganisationName id={n.organisationId} /> : "everyone"}
        </span>
        {now !== "Ended" && (
          <span className="flex gap-2">
            <Button label="Edit" size="small" outlined onClick={() => setEditing(true)} />
            <Button
              label="End it now"
              size="small"
              outlined
              loading={end.isPending}
              onClick={() => end.mutate({ noticeId: n.id })}
            />
          </span>
        )}
      </div>
      {end.error && <ErrorMessage error={end.error} doing="end it" />}
    </li>
  );
}

type Content = Pick<Notice, "message" | "level" | "startsAt" | "endsAt">;

/** A time as `datetime-local` has it: here, to the minute. */
function local(at: Date): string {
  const shifted = new Date(at.getTime() - at.getTimezoneOffset() * 60_000);
  return shifted.toISOString().slice(0, 16);
}

function Editor(props: {
  from?: Notice;
  submit: string;
  pending: boolean;
  error: unknown;
  onSubmit: (content: Content) => void;
  onCancel?: () => void;
  children?: React.ReactNode;
}) {
  const { from } = props;
  const [message, setMessage] = useState(from?.message ?? "");
  const [level, setLevel] = useState<NoticeLevel>(from?.level ?? "information");
  const [startsAt, setStartsAt] = useState(() => local(from ? new Date(from.startsAt) : new Date()));
  const [endsAt, setEndsAt] = useState(() => local(from ? new Date(from.endsAt) : new Date(Date.now() + 86_400_000)));
  const time = "rounded-md border border-line bg-white p-2 text-base";
  return (
    <form
      className="flex flex-col gap-4 rounded-lg border border-line bg-white p-4"
      onSubmit={(e) => {
        e.preventDefault();
        props.onSubmit({
          message: message.trim(),
          level,
          startsAt: new Date(startsAt).toISOString(),
          endsAt: new Date(endsAt).toISOString(),
        });
      }}
    >
      {props.children}
      <label className="flex flex-col gap-1 text-sm">
        Message
        <InputTextarea
          required
          rows={3}
          maxLength={500}
          value={message}
          onChange={(e) => setMessage(e.target.value)}
          className="max-w-full"
        />
        <small className="text-ink-soft">Make a link like this: [what's new](https://example.com).</small>
      </label>
      <div className="flex flex-wrap gap-4">
        <label className="flex flex-col gap-1 text-sm">
          Kind
          <select className={time} value={level} onChange={(e) => setLevel(e.target.value as NoticeLevel)}>
            <option value="information">Information</option>
            <option value="warning">Warning</option>
          </select>
        </label>
        <label className="flex flex-col gap-1 text-sm">
          Starts
          <input
            type="datetime-local"
            required
            className={time}
            value={startsAt}
            onChange={(e) => setStartsAt(e.target.value)}
          />
        </label>
        <label className="flex flex-col gap-1 text-sm">
          Ends
          <input
            type="datetime-local"
            required
            min={startsAt}
            className={time}
            value={endsAt}
            onChange={(e) => setEndsAt(e.target.value)}
          />
        </label>
      </div>
      {message.trim() && (
        <div className="flex flex-col gap-1" aria-label="Preview" role="group">
          <span className="text-sm text-ink-soft">How it will look</span>
          <NoticeBanner message={message.trim()} level={level} />
        </div>
      )}
      <div className="flex gap-2">
        <Button type="submit" label={props.submit} loading={props.pending} />
        {props.onCancel && <Button type="button" label="Cancel" text onClick={props.onCancel} />}
      </div>
      {props.error != null && <ErrorMessage error={props.error} doing="save the notice" />}
    </form>
  );
}
