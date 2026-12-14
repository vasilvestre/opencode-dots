---
name: panel
description: Use when a feature, a design, a protocol or a pull request needs more than one opinion: convenes a few independent experts who each read the real code, then writes one synthesis that keeps the real disagreements. Not for a typo, a mechanical fix, or a decision already taken.
---

# Convene a panel, then decide

One opinion is cheap and often wrong. A panel is a small number of experts with different
biases, each reading the same facts, answering alone, then one synthesis that keeps the
disagreement instead of averaging it.

## When

Convene for a feature, a public interface, a stored format, a rule that changes behaviour,
a review where the author and the panel disagree, or a plan whose cost is not obvious.

Skip when the change is mechanical, when the person only wants the work done, or when the
decision is already made and only the implementation is open.

## Pick the experts

You pick, like you pick subagents. Two are always there; the others follow the facts.

Always:

- the old external developer: less code, no new dependency, nothing kept "for later".
  Veto on scope nobody asked for, and on a check that cannot run.
- the devil's advocate: the strongest case against, and the case the plan does not cover.

Summon when:

- a person sees, clicks, types or reads it: UX/UI. Empty state, error message, what
  happens after the click, and what the person does when it fails.
- input crosses a trust boundary, a secret exists, a port listens or a job repeats:
  security and operations. What breaks at three in the morning, and who is paged.
- a protocol, a stored file, a public API or an on-disk format changes: the maintainer.
  What this costs in two years, and whether it is backward compatible.
- the feature exists to remove a pain: the person who has the pain. Does this solve it,
  or a nearby problem.
- the same run repeats a step, spends money or grows with the number of repositories:
  the cost owner. What it costs per run and per month.

Four experts is the default, six the ceiling. Above that, the answers repeat.

## Run it

Spawn them in one message, `background=true`, one subagent each, with the same facts: the
paths, the issue or pull request, the decision to make. Add the bias and the veto of that
expert, nothing else.

Each expert must read the code, the diff or the document. An opinion without a file path,
a line or a measurement is a guess, and you drop it.

Every expert answers in this shape and nothing more:

```
Position: one sentence.
Why: the fact that supports it, with the path or the command.
Risk: what breaks if this is wrong.
Would change my mind: the fact that would flip the verdict.
Verdict: yes / no / later.
```

## Write the synthesis

Answer in the language the person used. Five parts, in this order:

1. **What the panel agrees on.** Short, only what nobody disputes.
2. **Where it disagrees.** One line per side with its strongest reason. Never average: a
   split panel is information.
3. **What nobody knows.** The missing fact that would settle it, and how to get it.
4. **Recommendation.** With the conditions it holds under, and the part to cut.
5. **Verdict count.** For example 3 yes, 2 no, 1 later.

Drop a claim a file contradicts, and say in the synthesis which claim was dropped and why.

## Boundaries

- The panel reads and reasons. It never posts, commits, pushes or changes a setting: the
  shell steps own every side effect.
- Do not invent quotes, names or meetings. The experts have no name.
- Do not ask the panel the same question twice in a row. If it split, the missing fact is
  the answer, not another vote.
- A private pack ships `agent/` as it is, so the panel travels with the dot with no extra
  step.
