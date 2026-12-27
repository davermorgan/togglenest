import { useQueryClient } from "@tanstack/react-query";
import { Button } from "primereact/button";
import { InputText } from "primereact/inputtext";
import { Message } from "primereact/message";
import { useState, type FormEvent } from "react";
import { useNavigate } from "react-router";
import { ApiError } from "../api/client";
import { getGetMeQueryKey, useAcceptTeamInvite } from "../api/generated/identity";

// Someone who has already joined Togglenest uses a teammate's invite here
// (ADR 0028). Someone new gives it when they join.
export function JoinTeam() {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [code, setCode] = useState("");
  const accept = useAcceptTeamInvite({
    mutation: {
      onSuccess: async (org) => {
        await queryClient.invalidateQueries({ queryKey: getGetMeQueryKey() });
        await navigate(`/organisations/${org.id}`);
      },
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    accept.mutate({ data: { code: code.trim() } });
  };
  return (
    <section className="flex max-w-md flex-col gap-4">
      <h1 className="text-3xl">Join a team</h1>
      <p className="text-ink-soft">
        Type the code a teammate sent you to join their organisation. You'll keep your own too.
      </p>
      <form onSubmit={submit} className="flex flex-col gap-4">
        <label className="flex flex-col gap-1">
          <span className="text-sm font-medium">Team invite code</span>
          <InputText value={code} onChange={(e) => setCode(e.target.value)} required maxLength={40} />
        </label>
        {accept.error && <Message role="alert" severity="error" text={acceptError(accept.error)} />}
        <Button type="submit" label="Join the team" loading={accept.isPending} className="self-start" />
      </form>
    </section>
  );
}

function acceptError(error: unknown): string {
  const code = error instanceof ApiError ? error.code : undefined;
  switch (code) {
    case "invite_invalid":
      return "That code isn't valid: it may have been used or withdrawn, or have expired. Ask your teammate for a new one.";
    case "already_member":
      return "You're already in that organisation. The code still works for someone else.";
    case "organisation_full":
      return "That organisation has no room for anyone else.";
    default:
      return `Couldn't join: ${error instanceof Error ? error.message : String(error)}`;
  }
}
