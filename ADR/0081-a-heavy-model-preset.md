# 0081. A heavy model preset for the review roles

- Status: accepted
- Date: 2026-12-23
- Supersedes: 0052
- Superseded by: none

## Context

ADR 0052 settled how workflows read `model-presets.yaml`, with four required presets
(`light`, `default`, `claude_light`, `claude_default`). Its role table assigns the
review roles, `review-pr/review_model` and `fix-issue/review_model`, to `default`,
the same preset as the ordinary work roles. Catching a bug in a review needs a
stronger model than writing the code under review; with no preset for it, each
repository has to carry a per-role override for the reviewer, and a new review
role (the pack now adds `create-pr/review_model`) starts on `default` until someone
remembers to override it.

## Decision

We add a fifth required preset, `heavy`, alongside `light`, `default`, `claude_light`
and `claude_default`, so the reviewer model has one place. `review-pr/review_model`,
`fix-issue/review_model` and `create-pr/review_model` use `heavy`. The
`fix-issue/review_model` override in the tracked `model-presets.yaml` is dropped
because the preset now supplies its model. The new `create-pr/model` role joins the
table on `default`, and `create-pr/review_model` on `heavy`. Per-role overrides
still win over an assigned preset, and the dashboard Config view edits the `heavy`
preset like the others.

## Consequences

- One place sets the model every review role uses; a new repository gets the
  reviewer model without an override.
- Every `model-presets.yaml` must now carry `heavy`: validation refuses a file that
  lacks any of the five presets, and an existing local file needs the new key.
- The distinct reviewer and fixer check still applies, so `heavy` and the fixer's
  preset (or override) must resolve to different models.
- The tracked file's concrete value is deployment-specific (`litellm/heavy` here)
  and is edited through the Config view, not hardcoded in the code.

## Alternatives

- **Keep the per-role overrides only.** No new required preset, but every
  deployment repeats the reviewer override and a new review role silently falls
  back to `default`.
- **Reuse `default` for reviews.** Nothing to add, but the reviewer runs on the same
  model class it is meant to check.
- **A separate reviewer key per provider.** More preset keys than needed; the
  opencode review roles share one model well enough.
