# Concepts

**Account.** A person who has joined Togglenest. Identified by their sign-in provider's `sub`. Has a display name.

**Operator.** Someone who runs a deployment (`IDENTITY_OPERATORS`). Joins without an invite code and makes invite codes.

**Invite code.** Lets one person join while sign-up is by invitation. Looks like `ABCD-EFGH-JKMN`; expires after 1 to 90 days.

**Organisation.** Owns projects. Everyone who joins gets one, as its owner. Members are `owner` or `member`.

**Project.** The flags for one app or product, and its **environments**: `development` and `production` to start.

**Flag.** What an app asks for by **key**, e.g. `new-checkout`. Has a **type** (boolean, string, integer, float or object), named **variants** with values of that type, and for each environment a **setting**: on or off, and the variant served when on. Changes carry a **version** so two people can't overwrite each other.

**SDK key.** What an app evaluates flags with: one project, one environment. The secret starts `tn_` and is shown once.

**Evaluation.** An app asking for a flag's value over OFREP. If the flag's on in the key's environment, the answer is its variant's value (reason `STATIC`); if off, no value (reason `DISABLED`), so the app's default applies.
