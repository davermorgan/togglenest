# 0028. Inviting teammates to an organisation

- Status: Accepted
- Date: 2026-12-27

## Context

Organisations own projects so a team can share them (ADR 0006), and flags already asks identity who's in one. But nobody can be added: every organisation has one person in it. Inviting members is part of what one team needs, so it's open source (ADR 0014).

Joining Togglenest itself is by invite code while it's in private beta. A teammate usually hasn't joined yet, so an invitation to an organisation has to work for them too.

## Decision

### Team invites

- An **owner** makes a **team invite**: a code in the same form as an invite code (`ABCD-EFGH-JKMN`), for one person, as `member` or `owner`, expiring after 1 to 30 days (7 by default). They send it themselves. Togglenest doesn't email it, so it never holds an address for someone who hasn't joined.
- Someone who has **already joined** uses it from the web app (`POST /me/organisations`).
- Someone **new** types it where an invite code goes (`POST /me`). It counts as their invitation to Togglenest, even while sign-up is by invitation, and they join the team's organisation as well as getting their own. Their own comes second, so the web app opens the team's.
- Using a team invite deletes it. Unused ones are deleted when they expire. Owners can list and withdraw them.
- At most 20 invites waiting and 100 members in an organisation, so neither list needs pages.
- A deployment can allow fewer: `IDENTITY_MAX_MEMBERS` counts members and the invites waiting. The hosted beta sets **6**: an owner and **5 invites**. An invite that's withdrawn or expires, or someone leaving, frees its place.

### Members and roles

- **Members** can do everything with the organisation's projects, flags and SDK keys, and see who else is in it. **Owners** can also invite people, change roles and remove people. Finer roles may be paid for (ADR 0014).
- Anyone can **leave**. An organisation always keeps at least one owner: the last one can't leave, be removed or become a member until someone else is an owner.
- Someone removed loses access at their next request, because flags asks identity each time. SDK keys keep working: they belong to the project, not to whoever made them, so revoke any that person could have copied.
- When an owner leaves, is removed or becomes a member, the invites waiting are withdrawn, because they could have copied the codes.
- Members see each other's display names and roles. They don't see each other's `sub`: a membership has its own ID in the API.

### Keeping the rules under concurrency

Each change to who's in an organisation is a transaction that also writes to the organisation's document. Two at once conflict, and MongoDB retries one, so two owners can't both leave and the limits hold.

## Consequences

- Beta users can bring people in without an operator: 5 each. Whoever they invite gets an organisation of their own with 5 more, so the limit slows the beta's spread but doesn't stop it. An operator who wants to know who joined can't see team invites yet: that's for the admin console (#35).
- An unknown code is now refused even where none is needed (open sign-up, operators), rather than ignored, so a teammate with an expired code finds out.
- The hosted service's privacy notice has to say that teammates see your display name and role.
- Deleting an organisation, renaming one, and making a second one aren't covered here.
