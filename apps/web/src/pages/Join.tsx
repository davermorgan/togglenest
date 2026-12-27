import { useQueryClient } from "@tanstack/react-query";
import { Button } from "primereact/button";
import { InputText } from "primereact/inputtext";
import { Message } from "primereact/message";
import { useState, type FormEvent } from "react";
import { useAuth } from "react-oidc-context";
import { ApiError } from "../api/client";
import { getGetMeQueryKey, useJoin } from "../api/generated/identity";

// Joining makes the caller's account and their own organisation. While
// Togglenest is in beta it takes an invite code, except for operators (ADR 0006).
export function Join() {
  const auth = useAuth();
  const queryClient = useQueryClient();
  const [displayName, setDisplayName] = useState(auth.user?.profile.name ?? "");
  const [organisationName, setOrganisationName] = useState("");
  const [inviteCode, setInviteCode] = useState("");
  const join = useJoin({
    mutation: { onSuccess: () => queryClient.invalidateQueries({ queryKey: getGetMeQueryKey() }) },
  });

  const submit = (e: FormEvent) => {
    e.preventDefault();
    join.mutate({
      data: {
        displayName: displayName.trim(),
        ...(organisationName.trim() && { organisationName: organisationName.trim() }),
        ...(inviteCode.trim() && { inviteCode: inviteCode.trim() }),
      },
    });
  };

  return (
    <section className="flex max-w-md flex-col gap-4">
      <h1 className="text-3xl">Join the nest</h1>
      <p className="text-ink-soft">
        You'll get an organisation of your own: a nest for your projects and flags. Togglenest is still in the egg, in
        private beta, so you need an invite code to join. If a teammate sent you one, you'll join their organisation as well.
      </p>
      <form onSubmit={submit} className="flex flex-col gap-4">
        <label className="flex flex-col gap-1">
          <span className="text-sm font-medium">Your name</span>
          <InputText value={displayName} onChange={(e) => setDisplayName(e.target.value)} required maxLength={80} />
        </label>
        <label className="flex flex-col gap-1">
          <span className="text-sm font-medium">Organisation name (optional)</span>
          <InputText
            value={organisationName}
            onChange={(e) => setOrganisationName(e.target.value)}
            maxLength={80}
            placeholder="Your name, if you leave it empty"
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="text-sm font-medium">Invite code</span>
          <InputText value={inviteCode} onChange={(e) => setInviteCode(e.target.value)} maxLength={40} />
        </label>
        {join.error && <Message role="alert" severity="error" text={joinError(join.error)} />}
        <Button type="submit" label="Join" loading={join.isPending} className="self-start" />
      </form>
    </section>
  );
}

function joinError(error: unknown): string {
  const code = error instanceof ApiError ? error.code : undefined;
  switch (code) {
    case "invite_required":
      return "You need an invite code to join.";
    case "invite_invalid":
      return "That invite code isn't valid: it may have been used, or have expired.";
    case "organisation_full":
      return "Your teammate's organisation has no room for anyone else. Ask them to make some.";
    default:
      return `Couldn't join: ${error instanceof Error ? error.message : String(error)}`;
  }
}
