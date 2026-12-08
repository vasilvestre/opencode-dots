# Plan: Split visitor repository visibility by permission

Status: ADR 0051 is drafted as `proposed`. Implementation waits for ADR validation.

## Goal

Show repository names and presence to visitors with read access, while keeping detailed dashboard data restricted to visitors with push access.

## Scope

- Add ADR 0051 before changing behavior.
- Supersede ADR 0046 because read-only users gain a new, limited visibility tier.
- Keep ADR 0047 and the loopback owner model unchanged.
- Use `pull` as the default threshold for repository names.
- Keep `DOTS_MIN_PERMISSION=push` as an explicit override that also hides names from read-only users.
- Require `push` for every detailed repository endpoint and dashboard artifact.
- Keep OAuth organization approval, SAML authorization, and fail-closed filtering.
- Do not expose hidden repository names, counts, reasons, or raw GitHub responses.

## Steps

1. **Record the decision**
   - Create `ADR/0051-split-visitor-repository-visibility.md` with `bin/adr new`.
   - Mark it as superseding ADR 0046.
   - Define two tiers: `readable` for names/presence and `visible` for detailed data.
   - State that `pull` is the default name threshold and `push` remains an explicit override.
   - State that detailed data always requires `push`.
   - State that OAuth organization denial and SAML failure still hide both tiers.
   - Accept the ADR after approval and update `ADR/README.md` plus ADR 0046's supersede fields.
   - Proposed commit: `Split visitor repository visibility by permission`.

2. **Store both visibility tiers**
   - Compute readable and detailed repository sets during sign-in.
   - Persist both sets with an additive `readable` field in session version 1.
   - Migrate old entries by treating their stored set as readable only.
   - Keep their detailed set empty until the visitor signs in again.
   - Proposed commit: `Track readable and detailed visitor repositories`.

3. **Apply endpoint-specific filtering**
   - Use `readable` only for `/api/repos/names` and minimal Home presence rows.
   - Use `visible` for `/api/repos`, usage, hub topics, and every detailed repository endpoint.
   - Build name-only Home rows from an explicit allowlist: `repo` and `name_only` only.
   - Recompute totals so read-only rows do not leak detailed metrics.
   - Proposed commit: `Filter visitor endpoints by visibility tier`.

4. **Update Home**
   - Render a minimal row for readable-only repositories.
   - Show detailed rows only for repositories in the detailed set.
   - Keep the owner view unchanged.
   - Explain an empty visitor Home without claiming one exact cause.
   - Proposed commit: `Show repository presence without exposing details`.

5. **Update tests and documentation**
   - Cover read-only, push, mixed access, old sessions, fail-closed errors, hidden names, and zeroed totals.
   - Update `docs/dashboard-auth.md` and `cmd/dashboard/AGENTS.md`.
   - Proposed commit: `Document split visitor repository visibility`.

6. **Verify and deploy**
   - Run `bin/adr check`.
   - Run `npm run lint`.
   - Run `go test ./cmd/dashboard`.
   - Run `go vet ./...`.
   - Check read-only, push, mixed access, owner, and OAuth-denied states in a browser.
   - Run `make ci` if the focused checks pass.
   - Build `bin/dashboard` and deploy it only after the reviewed checks pass.

## Risks

- Read-only users learn that the dot works on a repository, but receive no operational details.
- Old sessions become names-only until the visitor signs in again, because their stored set cannot safely prove push access.
- Outstanding hub tokens can remain valid for up to 15 minutes after migration.
- Generic empty-state copy cannot identify the exact denial cause.
- OAuth organization approval and SAML authorization still sit in front of both tiers.

## Next:

```bash
bin/adr check
npm run lint
go test ./cmd/dashboard
go vet ./...
```
