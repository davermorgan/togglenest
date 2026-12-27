# Concepts

**Account.** A person who has joined Togglenest. Identified by their sign-in provider's `sub`. Has a display name.

**Operator.** Someone who runs a deployment (`IDENTITY_OPERATORS`). Joins without an invite code, and has the admin console (ADR 0029): makes invite codes, finds accounts and organisations, sees their projects, flags and SDK keys (never a flag's values or rules, or a key's secret), makes a member an owner, suspends and removes accounts and organisations, revokes leaked SDK keys, and sees what operators have done. Can't change anyone's flags. Set by configuration only.

**Operator action.** Something an operator changed: who, what, to what, when and, where it affects someone, why. Each service keeps its own, for a year. Nothing can alter one.

**Invite code.** Lets one person join while sign-up is by invitation. Looks like `ABCD-EFGH-JKMN`; expires after 1 to 90 days. An operator can revoke one that hasn't been used.

**Organisation.** Owns projects. Everyone who joins gets one, as its owner. A `member` can do everything with its projects; an `owner` also looks after who's in it (ADR 0028).

**Team invite.** Lets one person into an organisation, and into Togglenest if they haven't joined. An owner makes it and sends the code. Expires after 1 to 30 days.

**Project.** The flags for one app or product, and its **environments**: `development` and `production` to start.

**Flag.** What an app asks for by **key**, e.g. `new-checkout`. Has a **type** (boolean, string, integer, float or object), named **variants** with values of that type, and for each environment a **setting**: on or off, **rules** and a **default** (ADR 0027). Changes carry a **version** so two people can't overwrite each other.

**Limits.** The most projects an organisation can have, flags and SDK keys in each project, and requests a second with each SDK key. The deployment sets them, and an operator can give an organisation its own (ADR 0032).

**Notice.** Something an operator posts at the top of the web app, for everyone or one organisation, until it ends or each person dismisses it (ADR 0033).

**Suspended.** Stopped by an operator, until it's lifted or a time they gave (ADR 0030). A suspended account can't use Togglenest. A suspended organisation can be seen but not changed, and its apps keep getting its flags.

**Removed.** Deleted for good by an operator, with everything only it had: an organisation's projects, flags and SDK keys, or an account's place in its organisations.

**SDK key.** What an app evaluates flags with: one project, one environment. The secret starts `tn_` and is shown once. An operator can revoke a leaked one: it stops working, and stays in the project's list with the reason until a member removes it.

**Rule.** Serves something to evaluations whose **context** matches all its **conditions**, such as `email` ends with `@togglenest.com`. Rules are tried in order; the first that matches serves.

**Rollout.** Shares of a flag's variants, in tenths of a percent, such as 10% `on` and 90% `off`. The context's `targetingKey` decides which share someone's in, the same every time. A rule or the default can serve a rollout.

**Evaluation.** An app asking for a flag's value over OFREP, with its **evaluation context**: attributes of the user, used only to evaluate and never stored or logged. If the flag's off in the key's environment, no value (reason `DISABLED`), so the app's default applies. If it's on, a matching rule serves (`TARGETING_MATCH`), otherwise the default (`STATIC` without rules, `DEFAULT` with them); a rollout answers `SPLIT`, or `TARGETING_KEY_MISSING` without a `targetingKey`.
