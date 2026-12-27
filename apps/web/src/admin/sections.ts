import type { ComponentType } from "react";
import { Account, Accounts } from "./Accounts";
import { InviteCodes } from "./InviteCodes";
import { Organisation, Organisations } from "./Organisations";
import { Record } from "./Record";
import { LeakedKeys } from "./LeakedKeys";
import { Notices } from "./Notices";
import { Usage } from "./Usage";

export interface Section {
  /** Its path under /admin. */
  path: string;
  label: string;
  /** What it's for, on the console's home. */
  about: string;
  Page: ComponentType;
  /** The page for one thing in it, under its path. */
  detail?: { path: string; Page: ComponentType };
}

/** The console's sections: add one here and it has a link and a route. */
export const sections: Section[] = [
  {
    path: "people",
    label: "People",
    about: "Who has joined, and what they're in.",
    Page: Accounts,
    detail: { path: "account", Page: Account },
  },
  {
    path: "organisations",
    label: "Organisations",
    about: "Members, projects and flags, and giving one a new owner.",
    Page: Organisations,
    detail: { path: ":organisationId", Page: Organisation },
  },
  { path: "invite-codes", label: "Invite codes", about: "Let people into the beta, and see who joined.", Page: InviteCodes },
  { path: "sdk-keys", label: "SDK keys", about: "Find a leaked key from its secret, and revoke it.", Page: LeakedKeys },
  { path: "usage", label: "Usage", about: "Whose apps ask for flags most, and how that's changing.", Page: Usage },
  { path: "notices", label: "Notices", about: "Tell people something at the top of the web app.", Page: Notices },
  { path: "record", label: "Record", about: "What operators have done, for the last year.", Page: Record },
];
