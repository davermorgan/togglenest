import { useQueryClient } from "@tanstack/react-query";
import { Button } from "primereact/button";
import { InputNumber } from "primereact/inputnumber";
import { InputText } from "primereact/inputtext";
import { Message } from "primereact/message";
import { useState, type FormEvent } from "react";
import { ApiError } from "../api/client";
import { ErrorMessage } from "../api/ErrorMessage";
import {
  getListInviteCodesInfiniteQueryKey,
  useCreateInviteCode,
  useListInviteCodesInfinite,
  type InviteCode,
} from "../api/generated/identity";
import { Loading } from "../app/RequireAuth";

// Operators make invite codes for beta users (ADR 0006): each lets one
// person join, before it expires.
export function InviteCodes() {
  const codes = useListInviteCodesInfinite(
    { limit: 50 },
    { query: { getNextPageParam: (last) => last.nextCursor ?? undefined } },
  );
  if (codes.error instanceof ApiError && codes.error.code === "not_operator") {
    return <Message severity="info" text="Only operators can make invite codes." />;
  }
  return (
    <section className="flex flex-col gap-6">
      <h1 className="text-2xl font-semibold">Invite codes</h1>
      <NewInviteCode />
      {codes.isPending ? (
        <Loading label="Loading invite codes" />
      ) : codes.error ? (
        <ErrorMessage error={codes.error} doing="load the invite codes" />
      ) : (
        <>
          <table className="w-full text-left text-sm">
            <thead>
              <tr className="border-b border-teal-100">
                <th className="py-2 pr-4 font-medium">Code</th>
                <th className="py-2 pr-4 font-medium">Note</th>
                <th className="py-2 pr-4 font-medium">Status</th>
              </tr>
            </thead>
            <tbody>
              {codes.data.pages
                .flatMap((p) => p.items)
                .map((c) => (
                  <tr key={c.code} className="border-b border-teal-50">
                    <td className="py-2 pr-4 font-mono">{c.code}</td>
                    <td className="py-2 pr-4">{c.note}</td>
                    <td className="py-2 pr-4">{status(c)}</td>
                  </tr>
                ))}
            </tbody>
          </table>
          {codes.hasNextPage && (
            <Button
              label="More"
              outlined
              size="small"
              className="self-start"
              loading={codes.isFetchingNextPage}
              onClick={() => void codes.fetchNextPage()}
            />
          )}
        </>
      )}
    </section>
  );
}

export function status(c: InviteCode, now = new Date()): string {
  if (c.usedAt) return `Used ${new Date(c.usedAt).toLocaleDateString("en-GB")}`;
  if (new Date(c.expiresAt) <= now) return "Expired";
  return `Expires ${new Date(c.expiresAt).toLocaleDateString("en-GB")}`;
}

function NewInviteCode() {
  const queryClient = useQueryClient();
  const [note, setNote] = useState("");
  const [days, setDays] = useState<number | null>(14);
  const [made, setMade] = useState<string>();
  const create = useCreateInviteCode({
    mutation: {
      onSuccess: (c) => {
        setMade(c.code);
        setNote("");
        void queryClient.invalidateQueries({ queryKey: getListInviteCodesInfiniteQueryKey({ limit: 50 }) });
      },
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    create.mutate({ data: { ...(note.trim() && { note: note.trim() }), ...(days && { expiresInDays: days }) } });
  };
  return (
    <form onSubmit={submit} className="flex flex-col gap-2">
      <div className="flex flex-wrap items-end gap-2">
        <InputText
          aria-label="Note"
          placeholder="Who it's for (optional)"
          value={note}
          onChange={(e) => setNote(e.target.value)}
          maxLength={200}
        />
        <label className="flex flex-col gap-1 text-sm">
          Days until it expires
          <InputNumber value={days} onValueChange={(e) => setDays(e.value ?? null)} min={1} max={90} />
        </label>
        <Button type="submit" label="Make a code" icon="pi pi-ticket" loading={create.isPending} />
      </div>
      {made && (
        <p role="status">
          New code: <code className="font-mono font-semibold">{made}</code>
        </p>
      )}
      {create.error && <ErrorMessage error={create.error} doing="make the code" />}
    </form>
  );
}
