# Drafts of the legal pages

Drafts of the privacy notice and the terms of use for the hosted service. They aren't built: the site shows short "not ready yet" pages at `/privacy/` and `/terms/` instead.

To publish one, fill in the parts in square brackets, have it checked, then move it to `src/pages/` in place of the short page. While `draft: true` is set, the page shows a banner and the site's deploy refuses to publish it (ADR 0017).

Publish the privacy notice before people outside the beta can sign up, as the hosted service keeps their email address from then on.
