# 0030. Suspending and removing accounts and organisations

- Status: Accepted
- Date: 2026-12-27

## Context

Operators need to stop abuse, and to erase someone's data when they ask (#34). ADR 0029 put this last in the console because it can change what customers' apps get, and left two things to decide: what suspending an organisation does to evaluation, and how identity, which owns organisations, tells flags, which owns their projects.

## Decision

### Suspending

- **An account**: every operation answers `403 account_suspended`, in both services, except `GET /me`, which says why and until when. Its organisations, and their other members and apps, carry on.
- **An organisation**: nothing in it can be changed (`403 organisation_suspended`). Members can still see everything, leave, withdraw invites and revoke SDK keys, as a leaked key shouldn't have to wait. **Its SDK keys keep working**, so its customers' users see no difference. To cut an app off, revoke its key (#38).
- Either lasts until it's lifted, or ends by itself at a time the operator gives. Whoever it stops sees the reason.
- Flags learns of both by asking for the caller's membership, as it already does for each request (ADR 0005), so they take effect at the next one.
- Operators can't be suspended or removed: configuration alone says who they are (ADR 0029).

### Removing

- **An organisation** goes with its memberships, invites, projects, flags and SDK keys. Apps using those keys stop getting flags at once.
- **An account** goes with its memberships and any organisation only it is in. If it's the only owner of an organisation that others are in, removing it is refused (`409 last_owner`): make someone else an owner, or remove the organisation, first. Nobody loses their team's work because a colleague left.
- An invite code it used keeps when it was used, but not by whom, nor the note, which may name them.
- The record of what operators did keeps only IDs and the reason, for its year.
- Removing doesn't keep someone out: they can join again if they're let in. Suspending does. Their sign-in with the identity provider isn't touched.

### How identity tells flags

- Identity **calls flags as the operator**, through the gateway with their token, like any call between services (ADR 0005): `POST /flags/operator/organisations/{id}/remove`. Flags checks for itself that they're an operator. There's no queue, and no credentials for one service to act as another.
- In order: identity **locks** the organisation, so nothing is added to it; flags deletes its part; identity deletes its own. Each service's part is one transaction.
- If it stops part of the way, the answer is `503 removal_unfinished` and it stays locked. **Doing it again finishes it**, as flags is happy to delete what's already gone. The lock isn't lifted otherwise, because some of it may be gone.
- `IDENTITY_FLAGS_URL` says where flags is. A deployment without it can't remove anything, and is told so before anything's locked.

## Consequences

- Someone suspended for abuse can still use what they've set up until their keys are revoked or their organisation is removed.
- Identity reads the caller's account on every request.
- Identity and flags now call each other, though never in a loop: flags' answer to a removal needs only `GET /identity/operator`.
- A change flags was already making as the lock went on could be saved just after its part is deleted. Nothing can reach what's left.
- Owners deleting their own organisation or account could use the same steps later, once flags lets them ask.
- The hosted service should set `IDENTITY_OPERATOR_ACR` before this is released to prod, because it makes a stolen operator session worth more (ADR 0029).
