# 0082. A second review resumes the first one's session

- Status: accepted
- Date: 2026-12-24
- Supersedes: none
- Superseded by: none

Relates to [0006](0006-per-pull-request-memory.md) and [0080](0080-a-stopped-run-resumes-from-a-shell-written-checkpoint.md).

## Context

`review-pr` alternates a review and a fix, three rounds at most. Each review started a new agent session, so round two
read the repository again. It also read the wrong diff: the step after the fix replaced `diff.patch` with the fix alone.

Measured with pearl on three pull requests of this repository, `deepseek-flash`, four trials each, round two only:

| Round two | Model calls | Input outside the cache | Cost, mean |
| --- | --- | --- | --- |
| New session, the fix alone (before) | 9 | 59k | 2.1 c |
| New session, the whole diff | 13 | 92k | 3.2 c |
| The first review's session | 5 | 17k | 1.1 c |

All three found the defect planted in the fix, 12 times out of 12. On the largest pull request the new session ended with
one open finding in three trials of four, after three to five in round one; the resumed one never ended with fewer.

## Decision

We run the reviewer's rounds of one `review-pr` run in one opencode session. The run names it (`ses_dots...`), as the
last line of the prompt, and `bin/shim/opencode` turns that line into `-s`. Later rounds send a short prompt: what changed
is in `round.patch`, the fixer's account is in `worklog.md`, check your findings and review the change. `diff.patch` stays
the pull request's. The fixer keeps its own sessions, and a new run starts a new one (ADR 0006 holds).

A full review in a new session remains when the provider is `claude`, when opencode or the shim cannot name a session, when
the resumed round fails and when it writes nothing.

## Consequences

Round two costs about half. Over both reviews that is about 16%, since round one costs the same. A reviewer that keeps its
findings can also ask for one more fix round, which takes some of that back.

The gain needs a warm prompt cache and few calls: each call reads the whole conversation again. Not measured: round three,
and the `heavy` model.

## Alternatives

**awf's `conversation: continue_from`.** It does not cross `call_workflow`, and awf 0.13.1 records no cost for such a step.

**Give the new session the whole diff.** It costs 50% more than before and finds no more of the planted defects.
