import { useQueryClient } from "@tanstack/react-query";
import { Button } from "primereact/button";
import { Dropdown } from "primereact/dropdown";
import { Message } from "primereact/message";
import { useState } from "react";
import { ApiError } from "../api/client";
import { ErrorMessage } from "../api/ErrorMessage";
import {
  getListFlagsQueryKey,
  useDeleteFlag,
  useListFlags,
  useUpdateFlag,
  type Flag,
  type FlagEnvironment,
  type Project,
} from "../api/generated/flags";
import { Loading } from "../app/RequireAuth";
import { NestSwitch } from "./NestSwitch";
import { NewFlag } from "./NewFlag";
import { Targeting } from "./Targeting";
import { summary } from "./rules";

// The project's flags: for each environment, on or off, and the variant
// served when on.
export function FlagTable({ project }: { project: Project }) {
  const flags = useListFlags(project.id, { limit: 100 });
  const [adding, setAdding] = useState(false);

  return (
    <div className="flex flex-col gap-4">
      <div className="flex justify-end">
        <Button label="New flag" icon="pi pi-plus" size="small" onClick={() => setAdding(true)} />
      </div>
      <NewFlag project={project} visible={adding} onHide={() => setAdding(false)} />
      {flags.isPending ? (
        <Loading label="Loading flags" />
      ) : flags.error ? (
        <ErrorMessage error={flags.error} doing="load the flags" />
      ) : flags.data.items.length === 0 ? (
        <p className="text-ink-soft">
          Nothing in the nest yet. Make a flag for a feature that isn't ready, and hatch it when it is.
        </p>
      ) : (
        <>
          <p className="text-sm text-ink-soft">
            Switch a flag on to hatch it in that environment. While it's off, it stays in the nest and apps get
            their own default.
          </p>
          <table className="w-full text-left text-sm">
            <thead>
              <tr className="border-b border-line">
                <th className="py-2 pr-4 font-medium">Flag</th>
                {project.environments.map((e) => (
                  <th key={e.key} className="py-2 pr-4 font-medium">
                    {e.name}
                  </th>
                ))}
                <th className="py-2">
                  <span className="sr-only">Actions</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {flags.data.items.map((f) => (
                <FlagRow key={f.key} project={project} flag={f} />
              ))}
            </tbody>
          </table>
        </>
      )}
    </div>
  );
}

function FlagRow({ project, flag }: { project: Project; flag: Flag }) {
  const queryClient = useQueryClient();
  const refresh = () => queryClient.invalidateQueries({ queryKey: getListFlagsQueryKey(project.id) });
  const update = useUpdateFlag({ mutation: { onSettled: refresh } });
  const remove = useDeleteFlag({ mutation: { onSuccess: refresh } });
  const variants = Object.keys(flag.variants);
  // A boolean flag that's on serves true, so it has no variant to choose:
  // switching it on picks the variant whose value is true.
  const boolean = flag.type === "boolean";
  const onVariant = boolean ? Object.keys(flag.variants).find((v) => flag.variants[v] === true) : undefined;

  const [targeting, setTargeting] = useState<string | undefined>();

  const change = (environment: string, setting: FlagEnvironment, onSuccess?: () => void) =>
    update.mutate(
      {
        projectId: project.id,
        flagKey: flag.key,
        data: {
          name: flag.name,
          ...(flag.description !== undefined && { description: flag.description }),
          variants: flag.variants,
          environments: { ...flag.environments, [environment]: setting },
          version: flag.version,
        },
      },
      onSuccess ? { onSuccess } : {},
    );

  return (
    <tr className="border-b border-line align-top">
      <td className="py-3 pr-4">
        <span className="font-mono">{flag.key}</span>
        {flag.name && flag.name !== flag.key && <span className="block text-ink-soft">{flag.name}</span>}
        <span className="block text-xs text-ink-soft">{flag.type}</span>
        {update.error && <Message severity="error" className="mt-2" text={updateError(update.error)} />}
      </td>
      {project.environments.map((e) => {
        const setting = flag.environments[e.key] ?? { enabled: false, variant: variants[0] ?? "" };
        // With targeting, the default is part of it: switching on keeps it.
        const targeted = (setting.rules?.length ?? 0) > 0 || setting.rollout !== undefined;
        const described = summary(setting, onVariant);
        return (
          <td key={e.key} className="py-3 pr-4">
            <div className="flex flex-col items-start gap-2">
              <NestSwitch
                label={`${flag.key} in ${e.name}`}
                checked={setting.enabled}
                disabled={update.isPending}
                onChange={(enabled) =>
                  change(e.key, {
                    ...setting,
                    enabled,
                    ...(enabled && onVariant && !targeted && { variant: onVariant }),
                  })
                }
              />
              {!boolean && !setting.rollout && variants.length > 1 && (
                <Dropdown
                  aria-label={`${flag.key} variant in ${e.name}`}
                  value={setting.variant}
                  options={variants}
                  disabled={update.isPending}
                  onChange={(ev) => change(e.key, { ...setting, variant: String(ev.value) })}
                  className="w-36"
                />
              )}
              <button
                type="button"
                aria-label={`Targeting for ${flag.key} in ${e.name}${described ? `: ${described}` : ""}`}
                onClick={() => {
                  update.reset();
                  setTargeting(e.key);
                }}
                className="inline-flex items-center gap-1.5 text-sm whitespace-nowrap text-link underline-offset-2 hover:underline"
              >
                <i className="pi pi-sliders-h text-xs" aria-hidden="true" />
                {described ?? "Add targeting"}
              </button>
              {targeting === e.key && (
                <Targeting
                  flag={flag}
                  environment={e.name}
                  setting={setting}
                  saving={update.isPending}
                  error={update.error ? updateError(update.error) : undefined}
                  onSave={(next) => change(e.key, next, () => setTargeting(undefined))}
                  onHide={() => setTargeting(undefined)}
                />
              )}
            </div>
          </td>
        );
      })}
      <td className="py-3 text-right">
        <Button
          icon="pi pi-trash"
          text
          severity="danger"
          aria-label={`Delete ${flag.key}`}
          loading={remove.isPending}
          onClick={() => {
            if (window.confirm(`Delete ${flag.key}? Apps asking for it will get their default.`)) {
              remove.mutate({ projectId: project.id, flagKey: flag.key });
            }
          }}
        />
      </td>
    </tr>
  );
}

function updateError(error: unknown): string {
  if (error instanceof ApiError && error.code === "version_conflict") {
    return "Someone else changed this flag. Here's the latest: try again.";
  }
  return `Couldn't change the flag: ${error instanceof Error ? error.message : String(error)}`;
}
