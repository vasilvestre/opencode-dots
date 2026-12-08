# Two dots on one repository

ADR 0038, superseded by [ADR 0045](../ADR/0045-dots-do-not-talk-to-each-other.md) (dots do not talk to each other): the `dot` key stays as the one way to say, by configuration, which dot acts on a repository. Two dots (a personal one and a team's, or one per
teammate) can end up watching the same repository: a double review, two pushes. The `dot` key
settles it by configuration, with no network between the servers.

## Set it up

On each server, give the server its own id and name the owner of the shared repository:

```yaml
settings:
  dot_id: workstation        # this server; lowercase letters, digits, - and _, 1 to 40

repos:
  your-org/shared:
    dot: workstation         # this dot acts here
    review: true
    tend: true
```

On the other server the same repository carries `dot: workstation` and its own
`settings.dot_id: colleague`. That server then treats the repository as observe-only. `dot` also
works in `defaults` and in a profile.

## What it does

- `dot` requires `settings.dot_id`; without it `bin/repos` refuses the file and says so.
- A repository whose `dot` differs from this server's `dot_id` gets nothing generated: no rule in
  `awf-gh.yaml` (or an executor watcher file), no line in `tend.list`, `repos.map`, `sync.map` or
  `breaker.list`.
- Each generated file then carries a comment such as
  `# skipped: 3 repositories owned by another dot`. It is a count: names stay out of generated
  files.
- A repository with no `dot`, or with this server's own, is generated exactly as before. A file
  with no `dot` key generates byte-identical output.
- `bin/repos check` compares against what would be generated, so skipped repositories are
  expected and never reported as missing.
- `bin/repos features` lists the key.

## What it does not do

- No exchange between servers: no shared claims, no shared lessons, no shared memory. Claims
  (`docs/claims.md`) and lessons stay per server.
- It does not stop a server whose `repos.yaml` lacks the key: a forgotten key leaves two dots
  acting. A health warning is left for later.
- The database path of `bin/repos db` does not carry `dot_id` yet.

## Move a repository between two dots

Change the key on both sides, then run `make repos` on each: set `dot: <new owner>` in the old
owner's `repos.yaml` and in the new owner's. The old owner stops generating it, the new one starts.
Until both have run, either none or both act; run the new owner second if you prefer a short
overlap to a gap.

### Carry what the old dot learned

`bin/repo-move` carries the lessons, the memory and the fix worklogs of one repository by hand (dots do
not talk, ADR 0045). In this order:

1. On the old dot: `bin/repo-move export OWNER/REPO` writes an archive of `tend/<repo>` and `fix/<repo>`,
   without the checkouts, and of the review and reply folders that belong to the repository: a `repo` file
   names it. A folder without one counts when its metadata names the repository and its pull request number
   sits in held work of the repository (live or released), or its head branch `fix/<issue>-*` names an issue
   with a fix folder `fix/OWNER/REPO/issue-<issue>`.
2. On both dots: set `dot:` and run `make repos`.
3. Copy the archive to the new dot and run `bin/repo-move import FILE`. It refuses to overwrite an existing
   folder, and refuses an archive with a member outside the repository.
4. On the old dot: `bin/repo-move forget OWNER/REPO` deletes what is left. It refuses while `tend.list` or
   `repos.map` still lists the repository, or while held work names it.

`review-pr` and `reply-pr` write a `repo` file into each run folder they create. A folder made before that
has none: it moves and is forgotten only when its metadata names the repository and its pull request number
sits in held work of the repository (live or released), or its head branch `fix/<issue>-*` names an issue
with a fix folder `fix/OWNER/REPO/issue-<issue>`. Any other folder stays on the old dot and ages out through
`bin/prune-state`.
