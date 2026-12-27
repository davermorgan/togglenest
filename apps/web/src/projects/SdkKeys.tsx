import { useQueryClient } from "@tanstack/react-query";
import { Button } from "primereact/button";
import { Dropdown } from "primereact/dropdown";
import { InputText } from "primereact/inputtext";
import { useState, type FormEvent } from "react";
import { ErrorMessage } from "../api/ErrorMessage";
import {
  getListSdkKeysQueryKey,
  useCreateSdkKey,
  useListSdkKeys,
  useRevokeSdkKey,
  type CreatedSdkKey,
  type Project,
} from "../api/generated/flags";
import { Loading } from "../app/RequireAuth";

// SDK keys: what apps evaluate flags with, one environment each (ADR 0007).
// The secret is shown once, when made; Togglenest keeps only its hash.
export function SdkKeys({ project }: { project: Project }) {
  const queryClient = useQueryClient();
  const keys = useListSdkKeys(project.id);
  const refresh = () => queryClient.invalidateQueries({ queryKey: getListSdkKeysQueryKey(project.id) });
  const [created, setCreated] = useState<CreatedSdkKey>();
  const revoke = useRevokeSdkKey({ mutation: { onSuccess: refresh } });
  const envName = (key: string) => project.environments.find((e) => e.key === key)?.name ?? key;

  return (
    <div className="flex flex-col gap-6">
      <NewSdkKey
        project={project}
        onCreated={(k) => {
          setCreated(k);
          void refresh();
        }}
      />
      {created && (
        <div role="status" className="flex flex-col gap-2 rounded-lg border border-amber-300 bg-amber-50 p-4">
          <p className="text-sm">
            Your new key for {envName(created.environment)}. Copy it now: it won't be shown again.
          </p>
          <code className="break-all rounded bg-white p-2 font-mono text-sm">{created.secret}</code>
          <div className="flex gap-2">
            <Button
              label="Copy"
              icon="pi pi-copy"
              size="small"
              outlined
              onClick={() => void navigator.clipboard?.writeText(created.secret)}
            />
            <Button label="Done" size="small" text onClick={() => setCreated(undefined)} />
          </div>
        </div>
      )}
      {keys.isPending ? (
        <Loading label="Loading SDK keys" />
      ) : keys.error ? (
        <ErrorMessage error={keys.error} doing="load the SDK keys" />
      ) : keys.data.items.length === 0 ? (
        <p className="text-ink-soft">No SDK keys yet. Make one for each app and environment.</p>
      ) : (
        <ul className="flex flex-col divide-y divide-line">
          {keys.data.items.map((k) => (
            <li key={k.id} className="flex items-center justify-between gap-4 py-3">
              <div>
                <span className="font-medium">{k.name}</span>
                <span className="block text-sm text-ink-soft">
                  {envName(k.environment)} · <span className="font-mono">{k.hint}…</span> ·{" "}
                  {k.lastUsedAt ? `last used ${new Date(k.lastUsedAt).toLocaleDateString("en-GB")}` : "never used"}
                </span>
                {k.revoked && (
                  <span className="block text-sm text-red-700">
                    Revoked by Togglenest's operators on {new Date(k.revoked.at).toLocaleDateString("en-GB")}:{" "}
                    {k.revoked.reason} Apps using it no longer get flags, so give them a new key.
                  </span>
                )}
              </div>
              <Button
                label={k.revoked ? "Remove" : "Revoke"}
                size="small"
                severity="danger"
                outlined
                aria-label={`${k.revoked ? "Remove" : "Revoke"} ${k.name}`}
                onClick={() => {
                  if (k.revoked || window.confirm(`Revoke ${k.name}? Apps using it will stop getting flags.`)) {
                    revoke.mutate({ projectId: project.id, sdkKeyId: k.id });
                  }
                }}
              />
            </li>
          ))}
        </ul>
      )}
      {revoke.error && <ErrorMessage error={revoke.error} doing="revoke the key" />}
    </div>
  );
}

function NewSdkKey({ project, onCreated }: { project: Project; onCreated: (k: CreatedSdkKey) => void }) {
  const [name, setName] = useState("");
  const [environment, setEnvironment] = useState(project.environments[0]?.key ?? "");
  const create = useCreateSdkKey({
    mutation: {
      onSuccess: (k) => {
        setName("");
        onCreated(k);
      },
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    create.mutate({ projectId: project.id, data: { environment, name: name.trim() } });
  };
  return (
    <form onSubmit={submit} className="flex flex-col gap-2">
      <div className="flex flex-wrap gap-2">
        <InputText
          aria-label="Key name"
          placeholder="Key name, like Web app"
          value={name}
          onChange={(e) => setName(e.target.value)}
          required
          maxLength={80}
        />
        <Dropdown
          aria-label="Environment"
          ariaLabel="Environment" // names the arrow button; aria-label names the field
          value={environment}
          options={project.environments}
          optionLabel="name"
          optionValue="key"
          onChange={(e) => setEnvironment(String(e.value))}
        />
        <Button type="submit" label="Create key" icon="pi pi-key" loading={create.isPending} />
      </div>
      {create.error && <ErrorMessage error={create.error} doing="create the key" />}
    </form>
  );
}
