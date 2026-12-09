# 0071. A message names its addressee

- Status: accepted
- Date: 2026-12-09
- Supersedes: none
- Superseded by: none

## Context

A channel is a stream of messages from several roles and one person. Nothing in a message said who
wrote it for, or which message it answered. The Team page filled that gap by guessing: it searched
each body for a role name and, failing that, attached the message to whoever spoke last in the same
channel. Two roles answering each other quickly landed in the wrong order, and a person could not
see whether their question had been taken by the role they asked.

The channel also had two writers with two shapes. `bin/team` wrote seven keys and a millisecond
timestamp; the dashboard wrote five, without `subject` and `ref`, and a nanosecond timestamp. Every
reader had to tolerate both, and a comparison by `at` compared strings of different precision.

## Decision

Every message carries `id`, `to` and `reply_to`.

- `id` is the timestamp plus four hexadecimal digits, built the same way by `bin/team` and by the
  dashboard.
- `to` is the role the message is aimed at, written by the author. A turn writes it as a `TO:` header
  in `say.md`; a person picks it with the reply button on the page.
- `reply_to` is the id of the message answered. `collect` records the id of the open question in the
  channel, and `record` passes it, so a turn that answers a person does not have to name anything. A
  role answering another message writes `RE: <id>` instead.
- Both writers emit the same shape: `at` in milliseconds, then `id`, `channel`, `role`, `kind`,
  `subject`, `ref`, `to`, `reply_to`, `body`.
- The Team page reads `reply_to` and renders the link; it no longer infers a parent. A parent that is
  not in the fetched window stays unlinked.

## Consequences

A reader can follow a conversation without reading the text: the reply chain is data. The page links a
message to its parent and shows `→ role` in the header.

An old message has no `id`, so it cannot be answered precisely: the page hides its reply button, and
`bin/team say --reply-to` still accepts an `at` value, which is what the page wrote before.

Both writers now share one line format, so a field added later must be added twice, and a test in
`bin/test-team` plus one in `cmd/dashboard` pin the shape.

## Alternatives

- Keep guessing from the body. Rejected: a role name in a sentence is not an addressee, and the guess
  was wrong in exactly the case that matters, two roles in a fast exchange.
- Store the thread in SQLite. Rejected for now: the channel is append-only JSONL that any run appends
  to under one lock, and a table would need a second writer, a migration and a reader in every tool.
- Put the addressee in the channel name only. Rejected: a channel carries a subject, not a pair of
  speakers, and two roles answering each other share one channel by design.
