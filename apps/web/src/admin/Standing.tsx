import type { UseMutationResult } from "@tanstack/react-query";
import { Button } from "primereact/button";
import { InputText } from "primereact/inputtext";
import { useState, type ReactNode } from "react";
import { ErrorMessage } from "../api/ErrorMessage";
import type { Suspended } from "../api/generated/identity";
import { day } from "./Finder";

interface Change<T> {
  error: unknown;
  isPending: boolean;
  reset: () => void;
  mutate: (given: T, options?: { onSuccess?: () => void }) => void;
}

interface Props {
  /** An account or an organisation, by what it's called. */
  name: string;
  suspended: Suspended | undefined;
  removing: boolean | undefined;
  suspend: Change<{ reason: string; until?: string }>;
  lift: Change<{ reason: string }>;
  remove: Change<{ reason: string }>;
  /** What each does, said before it's done. */
  whatSuspendingDoes: ReactNode;
  whatRemovingDoes: ReactNode;
}

/** A generated mutation, taking just what Standing's forms give. */
export function over<V, T>(
  m: Pick<UseMutationResult<unknown, unknown, V>, "error" | "isPending" | "mutate" | "reset">,
  variables: (given: T) => V,
): Change<T> {
  return {
    error: m.error,
    isPending: m.isPending,
    reset: m.reset,
    mutate: (given, options) => m.mutate(variables(given), { onSuccess: () => options?.onSuccess?.() }),
  };
}

// Suspending, lifting and removing (ADR 0030), the same for an account and an
// organisation. They change what people, and maybe their apps, get: so each
// says what it does first.
export function Standing(props: Props) {
  const { suspended, removing, suspend, lift, remove } = props;
  const [open, setOpen] = useState<"suspend" | "lift" | "remove">();
  const start = (what: typeof open) => {
    [suspend, lift, remove].forEach((c) => c.reset());
    setOpen(what);
  };
  const close = () => start(undefined);
  const done = { onSuccess: close };
  return (
    <section aria-label="Standing" className="flex flex-col gap-4 rounded-lg border border-line bg-white p-4">
      <p role="status">
        {removing ? (
          "Removing it started but didn't finish. It's locked: remove it again to finish."
        ) : suspended ? (
          <>
            <strong>Suspended</strong> {suspended.until ? `until ${moment(suspended.until)}` : "until it's lifted"}:{" "}
            {suspended.reason}
          </>
        ) : (
          "In good standing."
        )}
      </p>
      {!open && (
        <div className="flex flex-wrap gap-2">
          {!removing && (
            <Button
              label={suspended ? "Change the suspension" : "Suspend"}
              size="small"
              outlined
              onClick={() => start("suspend")}
            />
          )}
          {!removing && suspended && (
            <Button label="Lift the suspension" size="small" outlined onClick={() => start("lift")} />
          )}
          <Button label="Remove" size="small" severity="danger" outlined onClick={() => start("remove")} />
        </div>
      )}
      {open === "suspend" && (
        <Form
          change={suspend}
          submit="Suspend"
          reasonFor="Why, for them to read"
          until
          onSubmit={(reason, until) => suspend.mutate({ reason, ...(until && { until }) }, done)}
          onCancel={close}
        >
          {props.whatSuspendingDoes}
        </Form>
      )}
      {open === "lift" && (
        <Form
          change={lift}
          submit="Lift"
          reasonFor="Why, for the record"
          onSubmit={(reason) => lift.mutate({ reason }, done)}
          onCancel={close}
        >
          Everything goes back to how it was, at once.
        </Form>
      )}
      {open === "remove" && (
        <Form
          change={remove}
          submit="Remove for good"
          reasonFor="Why, for the record"
          confirm={props.name}
          onSubmit={(reason) => remove.mutate({ reason })}
          onCancel={close}
        >
          {props.whatRemovingDoes} It can't be undone. Backups keep a copy until they expire. The record keeps only its
          ID and your reason, so leave names out of that.
        </Form>
      )}
    </section>
  );
}

const moment = (at: string) => `${day(at)}, ${new Date(at).toLocaleTimeString("en-GB", { timeStyle: "short" })}`;

function Form(props: {
  children: ReactNode;
  change: Pick<Change<never>, "error" | "isPending">;
  submit: string;
  reasonFor: string;
  until?: boolean;
  /** What has to be typed first. */
  confirm?: string;
  onSubmit: (reason: string, until: string | undefined) => void;
  onCancel: () => void;
}) {
  const [reason, setReason] = useState("");
  const [until, setUntil] = useState("");
  const [typed, setTyped] = useState("");
  const { change, confirm } = props;
  const danger = props.submit !== "Lift";
  return (
    <form
      className="flex flex-col gap-3 border-t border-line pt-4"
      onSubmit={(e) => {
        e.preventDefault();
        props.onSubmit(reason.trim(), until ? new Date(until).toISOString() : undefined);
      }}
    >
      <p className="max-w-prose">{props.children}</p>
      <InputText
        aria-label="Reason"
        placeholder={props.reasonFor}
        required
        pattern=".*\S.*"
        maxLength={500}
        value={reason}
        onChange={(e) => setReason(e.target.value)}
        className="w-96 max-w-full"
      />
      {props.until && (
        <label className="flex flex-col items-start gap-1 text-sm">
          Until (or leave empty, to lift it yourself)
          <input
            type="datetime-local"
            className="rounded-md border border-line bg-white p-2"
            value={until}
            onChange={(e) => setUntil(e.target.value)}
          />
        </label>
      )}
      {confirm !== undefined && (
        <label className="flex flex-col items-start gap-1 text-sm">
          <span>
            Type <strong>{confirm}</strong> to confirm
          </span>
          <InputText
            value={typed}
            onChange={(e) => setTyped(e.target.value)}
            autoComplete="off"
            className="w-96 max-w-full"
          />
        </label>
      )}
      <div className="flex flex-wrap gap-2">
        <Button
          type="submit"
          label={props.submit}
          {...(danger && { severity: "danger" as const })}
          loading={change.isPending}
          disabled={confirm !== undefined && typed.trim() !== confirm.trim()}
        />
        <Button type="button" label="Cancel" text onClick={props.onCancel} />
      </div>
      {change.error != null && <ErrorMessage error={change.error} doing="do that" />}
    </form>
  );
}
