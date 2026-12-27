# 0033. Notices in the web app

- Status: Accepted
- Date: 2026-12-27

## Context

Operators need to tell people things, such as planned maintenance or a new feature, without a deploy (#39).

## Decision

- **Notices live in identity.** It knows who's in which organisation, and the web app already asks it who you are. A service of their own would be more for self-hosters to run, for very little.
- **A notice** has a message, a kind (information or warning), a start and an end, and is for everyone or one organisation. An operator can change it or end it until it's over. Each is recorded (ADR 0029), but needs no reason: the notice says it all.
- **Text and links only.** The message is plain text, with Markdown's `[text](https://...)` for links and nothing else of Markdown. The web app builds the links itself and never treats the message as HTML, and only `https` addresses become links.
- **Anyone signed in sees current notices**, at the top of every page, until they dismiss them or they end. The web app asks again every five minutes. Dismissing is remembered with the account, so it holds on every device, and changing a notice doesn't bring it back: post another if people need to see it again.
- **Kept for a year** after it ends, then deleted. So is who dismissed it, a year after they did, or when their account is removed.
- **Written in our voice** (ADR 0020), and in British English. The console says so where you write one.

## Consequences

- Someone who isn't signed in doesn't see notices, so they can't explain why sign-in is down. A status page would be a separate decision.
- Nothing is emailed. Services don't know people's email addresses (ADR 0006), so telling every owner something urgent would need its own decision.
- One more small request to identity when the app opens.
