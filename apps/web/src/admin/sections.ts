import type { ComponentType } from "react";
import { InviteCodes } from "./InviteCodes";
import { Record } from "./Record";

export interface Section {
  /** Its path under /admin. */
  path: string;
  label: string;
  /** What it's for, on the console's home. */
  about: string;
  Page: ComponentType;
}

/** The console's sections: add one here and it has a link and a route. */
export const sections: Section[] = [
  { path: "invite-codes", label: "Invite codes", about: "Let people into the beta.", Page: InviteCodes },
  { path: "record", label: "Record", about: "What operators have done, for the last year.", Page: Record },
];
