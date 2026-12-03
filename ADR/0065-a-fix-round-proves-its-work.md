# 0065. A fix round proves its work, and the shell keeps the record

- Status: accepted
- Date: 2026-12-03
- Supersedes: none
- Superseded by: none

Relates to [0010](0010-review-fix-loop.md), which put the review and the fix in one run, and to
[0032](0032-trust-levels-per-repository.md), which says the tests of untrusted code run in a throwaway container.

## Context

The loop alternates `review` and `address` up to three times. Between two rounds, `address` rewrote
`worklog.md` with one line per finding: the finding, `file:line`, and the new line of code in backticks. The next
reviewer was told to open each named file, confirm the change, and write the confirmed ones as `- cleared:`
bullets quoting one exact line. A shell step, `verify`, then grepped each quote in the worktree and turned a
missing one into `- unverified:`.

Two checks, and the weaker one was the expensive one. `verify` ran `grep -rF` over the whole checkout, so a quote
copied from any file passed; it never read the `file:line` it was given; and nothing proved a test had run, though
`address` ran four to nine commands. The reviewer's manual pass read the same files again and re-derived what a
script could decide.

On 2026-12-03, pull request 112 hit the review timeout at 600 s twice. The second review round spent 41 000
reasoning tokens over 615 s against 30 000 over 545 s for the first, most of it re-reading what the previous round
claimed to fix. The loop was paying a model pass to duplicate a `grep`.

## Decision

We make the fix round produce a machine-readable proof, and the shell own the record.

`address` writes `proof.jsonl`: one JSON object per finding it clears, holding the file, the line, the exact new
line of code, and the checks it ran with their exit status. It keeps writing `worklog.md` for the reader.

`prove` replaces `verify`. It reads `proof.jsonl`, and for each record it requires that the quoted line sits in
the file the record names, within ten lines of the line it names. It writes the result into `review.md` under
`Cleared by the previous round:`: `- cleared:` for a claim it confirms, `- unverified:` for one it cannot, which
the `gate` counts as an open finding. It strips any `- cleared:` or `- unverified:` bullet the reviewer wrote, so
the record has one author. A fix round that changed the checkout and wrote no proof gets one `- unverified:` line
saying so.

`prove` runs no command. The tests of a pull request run in the sandbox that `bin/publish-gate` drives before a
push, under [0032](0032-trust-levels-per-repository.md); a second execution per round would repeat minutes of
work, and running a command taken from a file a model wrote is the untrusted path that rule closes.

The reviewer no longer checks the previous round's fixes. It reads `worklog.md` as context, reports what the diff
still shows, and writes no cleared bullet.

## Consequences

Easier: a second review round costs about what a first one costs, because it stops re-reading the fixes. The check
is stronger: it is per file and per line, where `grep -r` accepted a quote from anywhere. The record a reader sees
is the record the shell verified, not the model's claim.

Harder: `address` writes one more file, and a malformed record costs a whole round, since a claim it cannot parse
becomes an open finding. A quote copied from another file now fails, where the old check let it pass. A proof that
names the wrong line fails too, so the fix round must know where its change landed.

Not covered: the proof says nothing about whether the tests passed. The exit statuses in `checks` are the agent's
word. The sandbox at push is the only execution check, and it runs once per run, not once per round.

## Alternatives

**Let `verify` build the record from `worklog.md`.** The worklog is prose for a human: parsing a sentence, a
`file:line` and a fenced quote out of it breaks on the first differently worded line. A separate structured file
is the same work without the guessing.

**Have `prove` re-run the declared checks.** It closes the gap the exit statuses leave, but it runs code from the
pull request outside the sandbox, which the repository forbids, or inside it per round, which costs minutes each
time for a suite the push runs anyway.

**Keep the reviewer's manual check.** That is what we measured: a duplicated pass, a weaker shell check, and the
timeout that started this record.
