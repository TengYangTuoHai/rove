# Working in this repository

Rove is a Go + MyGo desktop app whose window is drawn by hand; there is no
layout JSON, template, or component framework.

**Prose here is a liability.** A rule that a test can check belongs in a test.
`docs_test.go` owns the README's shortcut table, the Chinese README's mirror of
the English one, and this file's size; CI owns formatting, `go vet`, the
translation check and generated-file freshness. Add the check, delete the
sentence.

What no check can catch, and what to do instead of guessing:

- Panel and pane surfaces are custom-drawn. Reuse the measurements and helpers
  the drawing code already uses rather than introducing a second set; a pixel
  value lives in exactly one place, and that place is code, not a document.
- User-visible text goes through `i18n.Text` with the English source string as
  the key, so new text means a message in every catalog under
  `internal/i18n/locales`. The catalogs and the source-to-key map are checked
  against each other, so a message that cannot be reached fails the tests.
- Third-party assets under `internal/assets` keep their own licences; do not
  move them without moving their notices.
- The colours and measurements were traced from the app this port follows, and
  the protocol notes for the bundled core sit beside the frame kinds in
  `internal/core/client.go`. Provenance lives next to the value it explains.
