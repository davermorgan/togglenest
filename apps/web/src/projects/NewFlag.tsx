import { useQueryClient } from "@tanstack/react-query";
import { Button } from "primereact/button";
import { Dialog } from "primereact/dialog";
import { Dropdown } from "primereact/dropdown";
import { InputText } from "primereact/inputtext";
import { InputTextarea } from "primereact/inputtextarea";
import { Message } from "primereact/message";
import { useState, type FormEvent } from "react";
import { ApiError } from "../api/client";
import { FlagType, getListFlagsQueryKey, useCreateFlag, type Project } from "../api/generated/flags";
import { parseVariants, variantExamples } from "./variants";

type Props = { project: Project; visible: boolean; onHide: () => void };

// A new flag starts off everywhere, in the nest, serving its default variant once it hatches (is switched on).
export function NewFlag({ project, visible, onHide }: Props) {
  const queryClient = useQueryClient();
  const [key, setKey] = useState("");
  const [name, setName] = useState("");
  const [type, setType] = useState<FlagType>("boolean");
  const [variantsText, setVariantsText] = useState("");
  const [defaultVariant, setDefaultVariant] = useState("on");
  const parsed = parseVariants(type, variantsText);
  const names = parsed.variants ? Object.keys(parsed.variants) : [];

  const reset = () => {
    setKey("");
    setName("");
    setType("boolean");
    setVariantsText("");
    setDefaultVariant("on");
    create.reset();
  };
  const create = useCreateFlag({
    mutation: {
      onSuccess: () => {
        void queryClient.invalidateQueries({ queryKey: getListFlagsQueryKey(project.id) });
        reset();
        onHide();
      },
    },
  });

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!parsed.variants) return;
    create.mutate({
      projectId: project.id,
      data: {
        key: key.trim(),
        ...(name.trim() && { name: name.trim() }),
        type,
        variants: parsed.variants,
        defaultVariant: names.includes(defaultVariant) ? defaultVariant : (names[0] ?? ""),
      },
    });
  };

  return (
    <Dialog header="New flag" visible={visible} onHide={onHide} className="w-full max-w-lg">
      <form onSubmit={submit} className="flex flex-col gap-4">
        <label className="flex flex-col gap-1">
          <span className="text-sm font-medium">Key</span>
          <InputText
            value={key}
            onChange={(e) => setKey(e.target.value)}
            required
            maxLength={100}
            pattern="[A-Za-z0-9][A-Za-z0-9._\-]*"
            placeholder="new-checkout"
            className="font-mono"
            aria-describedby="flag-key-hint"
          />
        </label>
        <small id="flag-key-hint" className="-mt-3 text-stone-500">
          What your code asks for. Letters, digits, dots, dashes, underscores.
        </small>
        <label className="flex flex-col gap-1">
          <span className="text-sm font-medium">Name (optional)</span>
          <InputText value={name} onChange={(e) => setName(e.target.value)} maxLength={80} />
        </label>
        <label className="flex flex-col gap-1">
          <span className="text-sm font-medium">Type</span>
          <select
            value={type}
            onChange={(e) => setType(e.target.value as FlagType)}
            className="rounded-md border border-stone-300 bg-white p-3"
          >
            {Object.values(FlagType).map((t) => (
              <option key={t}>{t}</option>
            ))}
          </select>
        </label>
        {type !== "boolean" && (
          <label className="flex flex-col gap-1">
            <span className="text-sm font-medium">Variants (JSON)</span>
            <InputTextarea
              value={variantsText}
              onChange={(e) => setVariantsText(e.target.value)}
              rows={4}
              placeholder={variantExamples[type]}
              className="font-mono"
            />
            {variantsText && parsed.error && <small className="text-red-700">{parsed.error}</small>}
          </label>
        )}
        {names.length > 0 && (
          <label className="flex flex-col gap-1">
            <span className="text-sm font-medium">Variant served once it hatches</span>
            <Dropdown
              aria-label="Default variant"
              ariaLabel="Default variant" // names the arrow button; aria-label names the field
              value={names.includes(defaultVariant) ? defaultVariant : names[0]}
              options={names}
              onChange={(e) => setDefaultVariant(String(e.value))}
            />
          </label>
        )}
        {create.error && <Message role="alert" severity="error" text={createError(create.error)} />}
        <div className="flex justify-end gap-2">
          <Button type="button" label="Cancel" text onClick={onHide} />
          <Button type="submit" label="Create flag" loading={create.isPending} disabled={!parsed.variants} />
        </div>
      </form>
    </Dialog>
  );
}

function createError(error: unknown): string {
  if (error instanceof ApiError && error.code === "flag_exists") return "There's already a flag with that key.";
  if (error instanceof ApiError && error.problem?.errors?.length) {
    return error.problem.errors.map((e) => `${e.field}: ${e.message}`).join("; ");
  }
  return `Couldn't create the flag: ${error instanceof Error ? error.message : String(error)}`;
}
