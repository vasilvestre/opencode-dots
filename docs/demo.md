# Demo: a ticket from Jira to a merged pull request

What the dot does for a team, and the steps to show it. The same page, in French and with the status of each
feature, is the demo sheet; this one is the repository's copy.

## The path of one ticket

1. **Ticket.** A person puts the label `dots` on a Jira ticket. `extensions/jira/bin/jira-take` (a tick task, every 5 minutes)
   labels it `dots-taken` and starts `fix-issue` ([sources-tracker](sources-tracker.md)).
2. **Analysis.** The item is classified (level 1, 2 or 3, [classification](classification.md)), then the agent
   reads the ticket and the checkout and writes a fix.
3. **Held.** At `propose` (the default for tickets) nothing leaves: the push, the pull request and the comment are
   held records ([autonomy](autonomy.md)).
4. **Release.** A person releases them on the Autonomy page. `publish-held` pushes the branch, opens the pull
   request (its body carries `Source: jira:KEY`) and comments the ticket, internally.
5. **Follow.** When the pull request is merged or closed, `extensions/jira/bin/jira-follow` (every 5 minutes) notes it on the
   ticket and labels it `dots-done`. No status transition.

## Run it

```bash
set -a; . ~/.config/dots/jira.env; set +a
extensions/jira/bin/jira-take      # instead of waiting 5 minutes
extensions/jira/bin/jira-follow    # after the pull request is merged or closed
extensions/weekly/bin/weekly-report vasilvestre/opencode-dots   # what the dot shipped, and what it cost
extensions/weekly/bin/weekly-reports         # one report file per client and ISO week
```

On the dashboard (`localhost:8099`): the badge names this server, the dots next to it are the servers it can see,
with their commit; Activity shows the run; Autonomy holds the proposal until it is released.

## What exists for a team

| Feature | Read |
| --- | --- |
| Jira trigger, internal notes, answer language, pull request link on the ticket | [sources-tracker](sources-tracker.md) |
| Follow a ticket's pull request to its end | [sources-tracker](sources-tracker.md) |
| One ceiling of autonomy per repository | [autonomy](autonomy.md) |
| Classification before any run | [classification](classification.md) |
| Workers pulling jobs from a queue | [remote](remote.md) |
| Several independent dots, a context badge, the dots you can see and their versions | [use-cases](use-cases.md), [dots](dots.md) |
| `Source: tracker:key` line in a pull request body | [sources-tracker](sources-tracker.md) |
| A weekly report file per client | [use-cases](use-cases.md) |
| Move a repository between dots | [dots](dots.md) |
| Retention of run folders | [retention](retention.md) |
| Emergency stop, circuit breaker, spend cap, patch guard | [pause](pause.md), [breaker](breaker.md), [budget](budget.md), [runner](runner.md) |

## Know before showing

- The Jira flow ran end to end once. A first run can stop early; run it again.
- At `propose` nothing goes out without the release click.
- No worker is connected on the workstation, so the queue is shown as a diagram.
- A view of counts and states across several servers is not built.
