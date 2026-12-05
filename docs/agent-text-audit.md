# What the agent-facing text was worth

A record of one audit, kept because it is the reason several documents are
gone and several tests exist. It is not instructions; nothing here is loaded
into an agent's context unless someone opens it.

## What was there

At the start of the audit the repository had no `AGENTS.md`, no skills and no
editor rules. The text an agent could read was:

| file | bytes | what it was |
|---|---|---|
| `docs/herdr-ui-spec.md` | 22,312 | a study of the app this port follows: 1:1 prose of every height, gap, radius and colour, plus a port map |
| `README.md` | 9,633 | user install guide with a development section |
| `README_CN.md` | 9,171 | a translated mirror of the README |

## What each claim turned out to be

- **Restated the code.** The spec's component measurements were a prose
  transcription of Go literals: its "agents header 41 (`pt14 pb5 px16`)"
  is `sidebar.go:251` `Height(41).Padding(14, 16, 5, 16)`; its resolved
  graphite theme is `theme.go:172 resolve()` line for line, including the
  `mix()` weights, and was already incomplete (no light branch); its frame-kind
  list is the `FrameData`…`FrameFacts` constants; its key table is
  `keys.macos.json`. That is roughly 18 of its 22 KB.
- **Wrong.** "Not ported: … peek" while `internal/ui/peek.go` was ported and
  wired as an overlay; "limit 500 entries per folder, 5,000 total" for the
  Files panel, a limit that exists nowhere in the code.
- **Stale.** Two of the port map's paths (`session.go`, `plugins/terminal`) did
  not resolve.
- **Mechanically checkable.** The README's shortcut table, the mirrored
  Chinese README (identical headings, fences, table rows and inline
  identifiers, one localized placeholder), the bundled core version, the
  28 message catalogs' reachability.
- **Genuinely irreducible.** Why the port looks like this at all, and what the
  bundled core changed between 0.1.19 and 0.1.22. Both now sit as comments next
  to the code they explain (`theme.go`, `client.go`), where the reader already is.

## What replaced it

`docs_test.go` owns the README's shortcut table (checked against both shipped
binding files), the Chinese README's mirror of the English one, and the byte
budget of `AGENTS.md`. `internal/i18n/reachability_test.go` owns the
source-string-to-key map. CI owns `gofmt`, `go vet`, `mygo i18n check` and
generated-file freshness (`mygo generate` must leave no diff).

The reachability test paid for itself immediately: `copyTerminalText` was
translated in all four catalogs and unreachable, so "Copy terminal text" had
always rendered in English. The map entry was missing.

## The ablation

Pre-registered before the first run: three text sets, three replicates each,
twenty-five minutes each, same prompt, same model, one commit per set differing
only in text files.

| arm | text |
|---|---|
| A | `AGENTS.md` + `README.md` + `README_CN.md` + the pruned 4.9 KB spec |
| B | `AGENTS.md` + `README.md` |
| C | `AGENTS.md` only (1.2 KB) |

Two tasks: six factual questions answered with citations, graded blind by a
different model against a ground-truth rubric (12 points); and one locale
message implemented end to end (add to four catalogs, regenerate, use it in the
Files panel, keep the checks green), scored by automated probes (12 points).

Result: **24/24 in all nine runs.** Every arm, every replicate, both tasks. The
nine diffs touched the same seven files and matched line for line except one
Traditional Chinese wording and whether the notice is indented by depth. Five
runs also wrote their own test for the new behaviour.

The transcripts say what the score could not:

| document | runs that opened it |
|---|---|
| `docs/herdr-ui-spec.md` | 1 of 3 |
| `README_CN.md` | 1 of 3 |
| `README.md` | 6 of 6 where present |
| `AGENTS.md` | loaded as root instructions in every run |

One run in arm C spent a command on `grep … README.md` in a tree that has no
README, which is the visible cost of removing a file agents expect.

## Verdict, and the rule that produced it

The pre-registered rule was: drop a text set unless its median beats the
smaller set by 2 points, and drop any document opened by fewer than two of its
three runs whatever the score. Both tasks hit the ceiling, so the score decides
nothing; the opening counts decide.

- `docs/herdr-ui-spec.md` — deleted. Opened by 1 of 3, duplicated code, and
  carried two false claims. Its irreducible residue moved into `theme.go` and
  `client.go` as comments.
- `README_CN.md` — kept, and reclassified as a human document rather than
  agent text. It is read by nobody in the tree and costs no context; the mirror
  test makes it free to keep accurate. This is a deviation from the letter of
  the rule, recorded here rather than hidden.
- `README.md` — kept for the same reason. No run needed it to finish either
  task, but nothing in the two tasks built or ran the app, and
  `go run .` needing an installed core is not checkable by any test.
- `AGENTS.md` — new, 1,406 bytes, and the only instruction text left. Its size
  is a test so it cannot quietly grow back.

Prose aimed at agents went from 22,312 bytes to 1,406. Total text in the tree
went from 41,116 to 18,922 bytes, and every removed claim is now either a test,
a CI step, or a comment beside the value it describes.
