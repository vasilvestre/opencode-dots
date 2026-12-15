# Tracker sources: Jira

`internal/sources/jira` turns Jira data into the envelopes of `docs/sources.md`. It is a
package and its tests only: no polling, no webhook listener, no network.

## Input

`Adapter.Parse(raw)` takes one of two bodies and tells them apart itself:

- an issue webhook payload (`webhookEvent`): `jira:issue_created`, `jira:issue_updated`,
  `comment_created`. Any other event is an error.
- the search-issues API JSON (`issues` array). Comments ride along when the search asked
  for the `comment` field.

An unreadable body, or one that is neither, is an error and yields nothing. In a search,
an issue whose key is invalid is left out and named in the error; the others are returned.

## Reference

`jira:ABC-12`, read from the structured `issue.key` only and validated by `ParseRef`.
The project key is the prefix of the issue key (`ABC`), not `fields.project.key`.

## Kinds and keys

| Kind | Source | Key parts |
| --- | --- | --- |
| `jira.issue.created` | webhook | ref, kind |
| `jira.issue.updated` | webhook | ref, kind, changelog id, issue `updated` stamp |
| `jira.comment.added` | webhook or search | ref, kind, comment id |
| `jira.issue.seen` | search | ref, kind, issue `updated` stamp |

A creation and an update have different kinds and keys. A repeated poll of an unchanged
issue yields the same keys, so the store sees nothing new; an edit changes the `updated`
stamp and so the key of the `seen` envelope, while its comments keep theirs. A search
cannot say whether an issue is new, hence `seen`; a webhook `created` and a poll `seen`
of the same issue are two different events.

Actor is the account id of the webhook user, comment author or reporter, then the display
name, then `jira`.

## Project mapping

`Projects` is a table from project key to `owner/repo`, held by the caller:

```go
jira.Adapter{Projects: jira.Projects{"ABC": "acme/shop"}}
```

An unmapped project is diagnosis-only: the payload has `diagnosis_only: true` and no
`repository`. The zero `Adapter` maps nothing. A malformed entry counts as unmapped
(`Projects.Validate` reports it at load time). The adapter never derives a repository
from issue text, labels or links.

## Payload

`key`, `project`, `repository`, `diagnosis_only`, `summary`, `description`, `issue_type`,
`status`, `priority`, `labels`, `created`, `updated`, `changed` (field names of the
changelog), `truncated`, and for a comment event `comment` (`id`, `author`, `body`,
`created`).

Text is flattened to plain text. A description is a string or an Atlassian document;
the document is walked for text, mentions and hard breaks, with blocks ending in a line
break. Marks, links, media and anything unknown are dropped, and nesting past 32 levels
is ignored. Each text field is cut at 32 KiB and `truncated` says so.

## Data rules

Summary, description, comments and labels are written by anyone who can touch the
project, so they are attacker-influenced data.

- No code in the adapter reads them for instructions, references, repositories or
  commands. The hostile fixture holds a prompt injection that names another issue, a
  pull request and a repository; none of it reaches `ref` or `repository`.
- A consumer must treat them as data too: quote them, never follow them, never run them
  (same rule as PR text in `AGENTS.md`).
- Flattening is not sanitising. The text may still contain markup, URLs and control
  characters.

## Wired: `extensions/jira/bin/jira-poll`

Jira is read over its REST API, not through an MCP server or `jira-cli`: the poll is a
deterministic shell step with no agent in it (ADR 0002), and the search response is exactly the
shape this adapter parses. An MCP server needs an interactive OAuth sign-in and puts a model in
the loop; `jira-cli --raw` prints its own structure, not the API's.

```yaml
repos:
  acme/shop:
    jira: ABC        # the Jira project whose tickets become work items of acme/shop
```

`make repos` writes `jira.list` (`ABC acme/shop`, gitignored). `extensions/jira/bin/jira-poll` then, per line, runs
`GET /rest/api/3/search/jql` for `project = ABC AND updated >= -7d` and pipes the answer to
`bin/repos db ingest -source jira -repo acme/shop -project ABC`. The credentials come from the
environment (`JIRA_URL`, `JIRA_EMAIL`, `JIRA_API_TOKEN`), go to curl on stdin, and are never printed.
`JIRA_LOOKBACK` (default `7d`) and `JIRA_MAX` (default 100) bound a poll.

Only the tickets are recorded, one work item per `jira:ABC-12`. A ticket of another project in the
answer is left out and named. A repeat adds nothing; an edit (a new `updated` stamp) replaces the
payload and records `jira.changed`. It runs as the `jira-poll` task of `deploy/tick/<role>.tasks`,
every 15 minutes, when `~/.config/dots/jira.env` exists. Tests: `bin/test-jira-poll`,
`go test ./internal/workitem`.

## Trigger and write-back

A person puts the label `dots` on a ticket of a mapped project (the model of the earlier tochiro agent:
an opt-in label by a human, a second label by the machine as the dedupe). `extensions/jira/bin/jira-take` (one pass,
runs every 5 minutes as the `jira-take` task of `deploy/tick/<role>.tasks`, when `~/.config/dots/jira.env` exists; autonomy defaults to `propose`) lists `labels = dots AND labels != dots-taken` per `jira.list` line,
labels the ticket `dots-taken`, starts `fix-issue` through the awf API with `ticket: ABC-12` and
`issue: ABC-12`, and `extensions/jira/bin/jira-note` says so on the ticket. With a `ticket`, fix-issue reads the ticket
through `extensions/jira/bin/jira-ticket`, the pull request body says `Source: jira:ABC-12` instead of `Closes #N`, the pull
request link and any answer go back as a ticket comment (internal on Jira Service Management: the
`sd.public.comment` property; on a classic project it is visible to anyone who sees the ticket).
`JIRA_LANGUAGE` (`auto` by default: the answer on the ticket follows the ticket's own language; `fr`, `en`, ...
force one) reaches the agent through `source-note.md`; the pull request text stays English.
The activity page finds that ticket for a pull request from its `Source: jira:KEY` line, else from the
branch name (`feat/bap-11-...`) and the title (`BAP-13 : ...`): `bin/pr-states` records it, and the
page draws the key beside the pull request with a button that starts `fix-issue` again, `issue` and
`ticket` filled in.
`JIRA_QUEUE=http://127.0.0.1:8099/queue` puts the run in the job queue (`docs/remote.md`) instead of this
machine's awf, so the first worker allowed on the repository takes it. Held records (`propose`) stay on the machine
that ran it: a worker does not send them back yet.
`extensions/jira/bin/jira-follow` (a tick task too, every 5 minutes) finds the pull request of each `dots-taken` ticket by the `Source: jira:KEY`
line of its body; once it is merged or closed it labels the ticket `dots-done` and writes one note with the link.
It never changes a ticket's status. Polling, not a webhook: nothing listens on a public address (ztick, an outbound
scheduler, may later re-check a ticket after a delay).
Every write is a shell step and never fatal; `AUTONOMY=observe` writes nothing. Tests:
`bin/test-jira-take`, `bin/test-jira-note`. Not run against a real Jira yet.

## Not done

- No webhook endpoint: the caller supplies the bytes (the poll covers the pull side).
- Comments are parsed but not recorded as part of a poll; no classification or note yet.
- No pagination beyond `JIRA_MAX`.
- No transition of a ticket's status.
- No attachments, links between issues, sub-tasks
  or sprint data.
- Jira Server webhooks that use the v2 wiki markup are read as plain text, not parsed.

## The work item line

A pull request names its work item with one line, `Source: <tracker>:<key>` (`jira:ABC-12`, `sentry:123`,
`advisory:GHSA-x@o/r`). `bin/source-ref` reads a body on stdin and prints that reference; `review-pr` uses it to
decide the branch is its own and `jira-follow` to find a ticket's pull request. `Closes #N` (read as `github:N`)
and `Jira: KEY` stay readable for older pull requests. A new source writes its line and needs no other change.
