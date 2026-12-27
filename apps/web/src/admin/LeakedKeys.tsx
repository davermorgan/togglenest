import { Button } from "primereact/button";
import { InputText } from "primereact/inputtext";
import { useState } from "react";
import { Link } from "react-router";
import { ErrorMessage } from "../api/ErrorMessage";
import { useFindSdkKey, useRevokeAnySdkKey, type FoundSdkKey } from "../api/generated/flags";
import { useGetAnyOrganisation } from "../api/generated/identity";
import { day } from "./Finder";

// When someone reports a leaked SDK key: which it is, from its secret, and
// stopping it (ADR 0029). The secret is only sent to be hashed: it isn't
// kept, nor put in an address.
export function LeakedKeys() {
  const [secret, setSecret] = useState("");
  const find = useFindSdkKey({ mutation: { gcTime: 0, onSuccess: () => setSecret("") } });
  return (
    <section className="flex flex-col gap-6">
      <h1 className="text-3xl">SDK keys</h1>
      <p className="max-w-prose text-ink-soft">
        Paste a leaked key's secret to see whose it is. A key used in browser code is public by design, as anyone can
        read it there: finding one in a web page isn't a leak on its own.
      </p>
      <form
        className="flex flex-wrap gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          find.mutate({ data: { secret: secret.trim() } });
        }}
      >
        <InputText
          aria-label="Secret"
          placeholder="tn_…"
          required
          maxLength={200}
          autoComplete="off"
          spellCheck={false}
          value={secret}
          onChange={(e) => setSecret(e.target.value)}
          className="w-[32rem] max-w-full font-mono"
        />
        <Button type="submit" label="Find it" icon="pi pi-search" loading={find.isPending} />
      </form>
      {find.error &&
        (find.error.status === 404 ? (
          <p role="status">No key here has that secret. It may have been revoked by its owner already.</p>
        ) : (
          <ErrorMessage error={find.error} doing="look for the key" />
        ))}
      {find.data && <FoundKey key={find.data.key.id} found={find.data} />}
    </section>
  );
}

function FoundKey({ found: { key, project } }: { found: FoundSdkKey }) {
  const organisation = useGetAnyOrganisation(project.organisationId);
  const [reason, setReason] = useState("");
  const revoke = useRevokeAnySdkKey();
  const revoked = revoke.data?.revoked ?? key.revoked;
  const facts = [
    ["Environment", project.environments.find((e) => e.key === key.environment)?.name ?? key.environment],
    ["Project", project.name],
    [
      "Organisation",
      <Link key="organisation" to={`/admin/organisations/${project.organisationId}`} className="text-link underline">
        {organisation.data?.name ?? project.organisationId}
      </Link>,
    ],
    ["Made", day(key.createdAt)],
    ["Last used", key.lastUsedAt ? day(key.lastUsedAt) : "Never"],
  ] as const;
  return (
    <section aria-label="The key" className="flex flex-col gap-4 rounded-lg border border-line bg-white p-4">
      <h2 className="text-xl">
        {key.name} <span className="font-mono text-base text-ink-soft">{key.hint}…</span>
      </h2>
      <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-1">
        {facts.map(([name, value]) => (
          <div key={name} className="contents">
            <dt className="text-ink-soft">{name}</dt>
            <dd>{value}</dd>
          </div>
        ))}
      </dl>
      {revoked ? (
        <p role="status">
          Revoked {day(revoked.at)}: {revoked.reason}
        </p>
      ) : (
        <form
          className="flex flex-col gap-2 border-t border-line pt-4"
          onSubmit={(e) => {
            e.preventDefault();
            revoke.mutate({ sdkKeyId: key.id, data: { reason: reason.trim() } });
          }}
        >
          <p className="max-w-prose">
            Revoking it can't be undone. Apps using it stop getting flags at once, and fall back to the defaults in their
            code. The project's members see that it was revoked, and the reason you give.
          </p>
          <div className="flex flex-wrap gap-2">
            <InputText
              aria-label="Reason"
              placeholder="Why, for its owner to read"
              required
              pattern=".*\S.*"
              maxLength={500}
              value={reason}
              onChange={(e) => setReason(e.target.value)}
              className="w-96 max-w-full"
            />
            <Button type="submit" label="Revoke this key" severity="danger" loading={revoke.isPending} />
          </div>
        </form>
      )}
      {revoke.error && <ErrorMessage error={revoke.error} doing="revoke the key" />}
    </section>
  );
}
