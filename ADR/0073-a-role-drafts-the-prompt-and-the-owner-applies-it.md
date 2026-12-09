# 0073. A role may draft the prompt it runs under, only the owner applies it

- Status: accepted
- Date: 2026-12-09
- Supersedes: none
- Superseded by: none

## Context

The team prompt decides what every turn of every role does: which files it reads, what it writes,
what it must not touch. The roles read it as a fact. No role can improve it, and the person who
owns the team tunes it by hand, in the frame, without ever reading what a role would have changed.

Two failures follow. A wording that misleads every turn stays for as long as nobody notices, and
a role that spotted the misleading rule can only say so in a message, which reads like an opinion
next to a diff. `bin/team propose` files a track, not a text: nobody can apply a track.

Giving a role the right to write the prompt itself is worse. The prompt is what keeps a role from
granting itself more than the roster allows, and a self-rewriting prompt turns every guard into a
suggestion.

## Decision

A role writes a complete replacement to `prompt.md` in its turn directory and says why in one
`PROMPT:` line. `record` files it through `bin/team prompt add ROLE WHY FILE`, which stores the
text under `STATE_DIR/team/prompts/` and one index line, and never touches the prompt in force.

The owner reads it on the Team page: the diff against the prompt in force, then a button that
writes the draft to `<frame>/prompts/team-turn.md`, keeping the previous text as
`team-turn.md.bak-<timestamp>`. The frame wins over the checkout, so an accepted draft takes
effect at the next turn with no merge and no deploy.

The diff is computed against the prompt in force, meaning the frame copy when it exists, else the
checkout's. Comparing a draft to a text nobody runs would show a change that is not one.

## Consequences

A role can propose a better prompt and cannot install it. The owner decides with the change in
front of them, which is the only arrangement where a prompt edit is reviewed at all.

Accepted drafts live in the frame, which is a local git repository: the history of the prompt is
the frame's history, not this repository's. A draft nobody applies stays in
`STATE_DIR/team/prompts/` until it is deleted, and nothing expires it.

The mechanism covers one file, `prompts/team-turn.md`. A draft that changes another prompt, or a
workflow, is still a track.

## Alternatives

- Let a role write the prompt and require a later review: the untrusted window is the whole turn
  that runs under the rewritten prompt, which is exactly what the roster exists to bound.
- Apply a draft automatically when two roles agree: agreement between two turns of the same model
  with the same prompt is not evidence, and the measurement to tell them apart does not exist yet.
- Store drafts as tracks in `proposals.jsonl`: a track is a sentence, and applying a sentence is a
  rewrite nobody reviewed.
