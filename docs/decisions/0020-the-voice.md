# 0020. The voice: keep it in the nest until it's ready to hatch

- Status: Accepted
- Date: 2026-12-17

## Context

The brand's mark is a switch whose knob is an egg when off and a chick when on (ADR 0018). The public site's headline already said "Keep it in the nest until it's ready", but the rest of the site and the web app said plain "on" and "off", so the brand stopped at the pictures.

## Decision

- **Text people read uses the nest.** A feature that isn't ready is *in the nest*; switching its flag on *hatches* it; things still to come are *in the egg* or *next to hatch*; a missing page *has flown*. This covers the public site's headlines, intros, guides and FAQs, and the web app's headings, empty states and help text.
- **Controls and facts stay plain.** Switches are on and off, buttons say what they do (**New flag**, **Create flag**, **Join**), and protocol terms (`DISABLED`, variants, SDK keys) keep their names. Where the nest describes a state, plain words are close by, such as "switched off: still in the nest", so nobody has to guess what "hatch" does to production.
- **Errors stay plain.** Someone reading an error needs to know what happened, not a joke.

## Consequences

- The site and the app sound like the brand, not only look like it.
- OpenFeature's and other flag services' words (enabled, disabled, on, off) are still there for anyone who searches for them or arrives from another tool.
- New text needs a little more thought: the nest where it helps, plain words where it doesn't.
