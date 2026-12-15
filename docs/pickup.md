# Pickup: a visible "a dot took this"

When `review-pr` starts on a pull request, `bin/pickup start` puts the label `dots:working`
and an eyes reaction on it. When the run ends, by any path, `bin/pickup stop` removes the
label. `fix-issue` does the same on the issue it works on: `pickup start` runs before the
checkout, so the label shows a run that waits on the lock, and `release stop` runs before
the run ends, by any path. Both are never fatal, and `autonomy: observe` writes nothing.

A `fix-issue` run on a Jira ticket labels nothing: its item is a ticket key, not a GitHub
issue. `extensions/jira/bin/jira-take` already comments on the ticket when it starts the run.

`fix-issue` writes a `pickup` marker in its run directory (`STATE_DIR/fix/OWNER/REPO/issue-N`)
when it sets the label, and `release` removes the label only when that marker exists. A run
that did not label the issue never takes the label off.

It is a signal for people. It is not a lock and no dot reads it (ADR 0045: dots do not talk).
A branch veto is still `bin/claim` (ADR 0026).

## Who took it

On a team's server the watcher queues each event and a worker claims it ([remote.md](remote.md),
[executors.md](executors.md)): the claim is what says which machine took the work, and the dashboard's Activity
view shows the worker. The label is for the people looking at the pull request or the issue.

`review-pr` and `fix-issue` set the label today; `reply-pr` and `fix-ci` do not yet.

Test: `bin/test-pickup`.
