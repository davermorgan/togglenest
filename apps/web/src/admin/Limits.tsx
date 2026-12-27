import { useQueryClient } from "@tanstack/react-query";
import { Button } from "primereact/button";
import { InputText } from "primereact/inputtext";
import { useState } from "react";
import { ErrorMessage } from "../api/ErrorMessage";
import {
  getGetLimitsQueryKey,
  useGetLimits,
  useSetLimits,
  type Limits as Values,
  type OrganisationLimits,
} from "../api/generated/flags";

const kinds = [
  { key: "projects", label: "Projects" },
  { key: "flags", label: "Flags in each project", max: 1000 },
  { key: "sdkKeys", label: "SDK keys in each project" },
  { key: "requestsPerSecond", label: "Requests a second for each SDK key" },
] as const;

const show = (n: number | undefined) => n?.toLocaleString("en-GB") ?? "No limit";

// What an organisation can have, and giving it limits of its own (ADR 0032).
export function Limits({ organisationId }: { organisationId: string }) {
  const limits = useGetLimits(organisationId);
  const [editing, setEditing] = useState(false);
  if (limits.error) return <ErrorMessage error={limits.error} doing="load the limits" />;
  if (!limits.data) return null;
  const { defaults, own } = limits.data;
  return (
    <section aria-label="Limits" className="flex flex-col gap-3">
      <h2 className="text-xl">Limits</h2>
      {editing ? (
        <Edit organisationId={organisationId} limits={limits.data} onDone={() => setEditing(false)} />
      ) : (
        <>
          <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-1">
            {kinds.map(({ key, label }) => (
              <div key={key} className="contents">
                <dt className="text-ink-soft">{label}</dt>
                <dd>
                  {show(own[key] ?? defaults[key])}
                  {own[key] !== undefined && (
                    <span className="text-ink-soft"> · its own, instead of {show(defaults[key]).toLowerCase()}</span>
                  )}
                </dd>
              </div>
            ))}
          </dl>
          <Button label="Change the limits" size="small" outlined className="self-start" onClick={() => setEditing(true)} />
        </>
      )}
    </section>
  );
}

function Edit(props: { organisationId: string; limits: OrganisationLimits; onDone: () => void }) {
  const { organisationId, limits, onDone } = props;
  const queryClient = useQueryClient();
  const [own, setOwn] = useState<Values>(limits.own);
  const [reason, setReason] = useState("");
  const set = useSetLimits({
    mutation: {
      onSuccess: (changed) => {
        queryClient.setQueryData(getGetLimitsQueryKey(organisationId), changed);
        onDone();
      },
    },
  });
  return (
    <form
      className="flex flex-col gap-3 rounded-lg border border-line bg-white p-4"
      onSubmit={(e) => {
        e.preventDefault();
        set.mutate({ organisationId, data: { own, reason: reason.trim() } });
      }}
    >
      <p className="max-w-prose">
        Leave one empty for this deployment's own limit. A lower one doesn't remove anything they have. A new rate takes
        up to a minute; apps over it are asked to wait, and use the flags they last had.
      </p>
      {kinds.map(({ key, label, ...kind }) => (
        <label key={key} className="flex flex-col items-start gap-1 text-sm">
          {label}
          {/* Not PrimeReact's InputNumber: it doesn't reliably say when it's emptied. */}
          <InputText
            type="number"
            value={own[key] === undefined ? "" : String(own[key])}
            placeholder={show(limits.defaults[key])}
            min={1}
            max={"max" in kind ? kind.max : 1_000_000}
            step={1}
            onChange={(e) => {
              const { [key]: _, ...others } = own;
              setOwn(e.target.value ? { ...others, [key]: Number(e.target.value) } : others);
            }}
          />
        </label>
      ))}
      <InputText
        aria-label="Reason"
        placeholder="Why, for the record"
        required
        pattern=".*\S.*"
        maxLength={500}
        value={reason}
        onChange={(e) => setReason(e.target.value)}
        className="w-96 max-w-full"
      />
      <div className="flex flex-wrap gap-2">
        <Button type="submit" label="Save the limits" loading={set.isPending} />
        <Button type="button" label="Cancel" text onClick={onDone} />
      </div>
      {set.error && <ErrorMessage error={set.error} doing="change the limits" />}
    </form>
  );
}
