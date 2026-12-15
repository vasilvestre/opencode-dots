# 0078. A sensitive change is held on its diff, not on the words of the item

- Status: accepted
- Date: 2026-12-15
- Supersedes: 0040
- Superseded by: none

This record replaces the sensitive vocabulary of
[0040](0040-classification-and-autonomy-ceiling.md): the three levels, the
autonomy ceiling, the merge scope and the rest of 0040 stay as written. It
changes where a sensitive item is caught.

## Context

0040 let a sensitive vocabulary force level 3 as a floor:
`workflows/data/classify-floor.txt` lists `auth`, `permission`, `payment`,
`secret`, `token`, `migration` and `network`, and a match anywhere in the item's
prose forced level 3, "a human diagnosis". A gate rule then turns every
publication of a class 3 item into a note.

The word list reads the wrong object. On 2026-12-15, two issues of the dot's own
tracker were forced to level 3 by the same word: #108 ("the delegates of settings
speak for the owner") and #140 ("workers: a repository assigned to a developer's
worker"). Both discuss a *worker token* (`dwt_…`), which is the job queue's
credential, not authentication. Both runs analysed, wrote the fix, held it and
printed a pointer comment; no branch was pushed, and the work only went out on a
second run with `classify: off`. The reverse is true too: an issue that says
"repair the broken login" contains none of the listed words, so it rates 1 and a
patch that rewrites how a session is checked would be pushed at `act`.

The guarantee was right: a change that touches authentication must not leave
without a person. Its trigger was a word in the request instead of the change.

## Decision

We move the sensitive floor from the words of the item to the paths of the diff.

1. **The words are a hint.** `_classify-item` still scans the item's prose with
   `workflows/data/classify-floor.txt` and records the hits in `floor`, but the
   level stays the agent's. Only an uncaptured item text (`item.txt` empty) still
   forces 3.
2. **The diff is checked.** `bin/publish-gate push` at `act` and `auto` reads the
   paths of the patch in `GATE_ARTIFACT` (a plain diff or a format-patch) and
   compares them with `workflows/data/sensitive-paths.txt`: authentication,
   permissions, login, passwords, secrets and keys, migrations, payments, crypto,
   OAuth, sessions, worker tokens, network settings. A match holds the push for a
   person: exit 3, a held record whose reason names the path, whatever the item
   class. The existing `publish-held` workflow releases it.
3. **A held push holds its pull request.** While a held push record waits for a
   ref, the gate also holds the `open-pr` of that ref, so the two records are
   released in order (`docs/publish-held.md`).
4. **A check that cannot run refuses.** A missing list or a missing patch refuses
   the push (exit 5), as the sandbox check already does.

## Consequences

- An ordinary issue that mentions a token no longer loses its run; a change that
  touches `internal/auth/` or a migration is held even when the issue never used
  the word.
- The reviewer looks at the real diff, which is the thing being approved.
- A patch may be held for a path name alone (`bin/worker-token`, a session
  helper renamed in passing). That costs one human look, the same price 0040
  accepted for a level set too high.
- A change that weakens authentication without touching any listed path still
  passes at `act`. The list is paths; it catches the files that hold the code, not
  the intent. That is the same exposure every change has outside the list.
- The list is editable without a code change, like the word list was.

## Alternatives

- **More precise words.** A list of phrases or a co-occurrence rule ("token" next
  to a change verb) stays a guess about the words of a request, and still misses
  "repair the broken login".
- **A second agent question** ("does this item ask to change authentication?")
  adds a model call, a cost and a new way to be wrong, for a question the diff
  answers for free.
- **Keep the floor and lower the level when the model is confident.** Two
  ratings with one gate is harder to explain than one gate that reads the change.
