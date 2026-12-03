# 0065. An evidence export lists what one repository sent to which model

- Status: proposed
- Date: 2026-12-03
- Supersedes: none
- Superseded by: none

## Context

Use case D1 of `docs/use-cases.md` asks for "an export of what was sent to the model" per repository, and
`docs/use-cases.md:202` still lists it as the missing part of D1 and D3. `docs/retention.md` says the same:
an evidence export is not built. The dot knows a run's cost (`cost_usd`, [0008](0008-run-cost-comes-from-awf.md))
but not which model, which provider, how much text or which files an agent step sent. [0032](0032-trust-levels-per-repository.md)
leaves "what is logged per run, for how long, and who may read it" open, so nothing says what an export may
contain. Without it, a client who asks "which model saw my code" gets no answer the dot can prove.

## Decision

We record one row per agent step in the control-plane database
([0024](0024-control-plane-database.md)): repository, run identifier, workflow and state name, model, provider,
the byte size and a SHA-256 of the prompt file, and the time. awf renders the final text inside the agent step
and exposes neither it nor a run identifier, so the dot records the prompt template file, not the text after
substitution. The row is written by a shell step, `bin/evidence-record`, that follows each agent step and never
fails the run, so the agent writes nothing about itself ([0002](0002-shell-steps-own-side-effects.md)). A step
that failed is not recorded.

`bin/evidence-export OWNER/REPO [--since DATE]` prints the rows of that one repository, newest first, as JSON on
stdout. It never names another repository. It never prints the text itself: the hash lets a client check a text
they hold, and the text stays in the run folder under the retention of `bin/prune-state`. `bin/prune-state
--apply` deletes the rows older than its `--days` value in the same pass that deletes the folders, so the
retention period bounds the export by construction.

Only the owner runs the command. A read through the dashboard waits for the roles of
[0037](0037-dashboard-users-and-roles.md), and each export writes one row to the `audit` table.

## Consequences

D1 gets an answer to "which model and provider saw this repository, when, and how much", without copying prompts
into new files. D2 gets a record it can hand to an auditor, and the person purge of
[0066](0066-purge-of-a-person-deletes-the-runs-that-name-them.md) builds on the same table.

It needs a migration in `internal/store/store.go`, a writer in the agent step of each workflow, and a test with the
e2e fakes. It cannot show what a provider logged on its own side, and it cannot recover steps run before the
migration. Each agent step writes one more row, a small cost on every run.

## Alternatives

- Write a sidecar file in each run folder. Simpler, but one repository's export then means walking every folder,
  and age-based pruning would drop the evidence with the folder instead of by one rule.
- Read awf's event log (`internal/runrecorder`). It holds timing and cost, not the provider or a hash of what was
  sent, and its format belongs to awf.
- Export the text too. It copies client code into a second place and breaks the retention promise.

## Open questions

- Whether `--text RUN` is ever offered, and to which role, once [0037](0037-dashboard-users-and-roles.md) has roles.
- Token counts and the run identifier: they need awf to expose them to a step.
- `file-upstream`, whose two agent steps are not recorded yet: its `repo` input may name the upstream repository.
