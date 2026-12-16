# 0018. The brand: off is an egg, on is a chick

- Status: Accepted
- Date: 2026-12-16

## Context

Togglenest's only mark was a plain teal switch. ADR 0016 has the public site share the web app's colours, body font and icon, which keeps the two alike but gives the site nothing of its own.

## Decision

- **The mark is a switch whose knob is a chick.** Off is an egg, on is a chick, wherever a flag's state is drawn.
- **Colours:** ink `#0b2e3b`, sky `#9adfe0`, chick `#ffcb2d` and beak `#f4681e`. Text is ink on the light colours, and white on ink.
- **Type:** Gabarito for headings, Figtree for text and DM Mono for code, all under the SIL Open Font License. The site serves them itself.
- **The public site uses it first.** It no longer shares the web app's colours, body font and icon, which replaces that part of ADR 0016. The rest of 0016 stands: static pages, and no JavaScript.

## Consequences

- Until the web app follows, the site and the app look different.
- The logo's name is drawn as shapes, so it needs no font. Changing the name means drawing it again.
- The state of a flag is never shown by the drawing alone: there's always a label or text beside it.
