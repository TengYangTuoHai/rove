# Working in this repository

Rove is a Go + MyGo desktop app whose window is drawn by hand; there is no
layout JSON, template, or component framework. `go build ./...` and
`go test ./...` are the only build steps.

**Prose here is a liability.** Every rule that can be checked belongs in a test
or CI, not in this file. `docs_test.go` owns the README's shortcut table, the
spec's port map and "not ported" list, the bundled core version, the Chinese
README's mirror of the English one, and this file's size. Add the check, delete
the sentence.

What no check can catch, and what to do instead of guessing:

- Panel and pane surfaces are custom-drawn in `internal/ui`. Reuse the
  constants and helpers it already draws with rather than introducing a second
  set of measurements; a signed-off pixel value lives in exactly one place.
- User-visible text is looked up through `i18n.Text` with the English source
  string as the key, so a new message means `internal/i18n/locales/*.json` plus
  `go tool mygo generate`. CI runs `go tool mygo i18n check`; a missing
  translation fails the build rather than falling back silently.
- Feature parity with the original app is described in
  `docs/herdr-ui-spec.md`. That file records provenance and the port map only;
  if you find yourself adding measurements to it, they belong in code.
- Third-party assets under `internal/assets` keep their own licences; do not
  move them without moving their notices.
