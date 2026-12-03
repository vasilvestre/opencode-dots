# 0066. A purge of a person deletes the runs that name them

- Status: proposed
- Date: 2026-12-03
- Supersedes: none
- Superseded by: none

## Context

Use case D2 of `docs/use-cases.md` asks for a right to erasure: purge a repository, a person, a client. A
repository purge exists (`bin/repo-move forget`, which reads the `repo` file of each run folder). A person purge
does not, because nothing stores a person per run. The author of a pull request appears only in
`reviews/pr<N>-<sha>/meta.json`, copied from `gh pr view`, and is never indexed. `docs/retention.md` says a purge
by person is not built.

## Decision

We depend on [0065](0065-evidence-export-lists-what-a-repository-sent.md): the record of each agent step also
carries the login of the person whose work the run handled (the pull request or issue author). Run folders get an
`author` file next to the `repo` file, written by the same steps.

`bin/repo-move purge-person LOGIN` lists every run folder and database row that names the login, and deletes
nothing. With `--apply` it deletes them and writes one `audit` row that keeps only the fact, the time and a hash
of the login, never the login itself. Its output ends with what it cannot reach: comments already posted on
GitHub, anything a provider logged, and the workspace memory of
[0025](0025-workspace-memory-single-writer.md).

Folders made before the `author` file carry no login. The command reads the author from `meta.json` when it
exists, and otherwise says how many folders it could not attribute, as `forget` does today.

## Consequences

D2 gets a person purge built on the same record as the export, with no second index to keep in agreement. A
purge is irreversible and partial by nature: the dot cannot erase what GitHub or a provider holds, so the output
states that instead of implying a full erasure.

It needs the `author` field, a migration for the lookups, and a decision on who may run it
([0037](0037-dashboard-users-and-roles.md)); until then, the owner only.

## Alternatives

- Search folders by grepping logins at purge time. No schema change, but it misses any run whose text does not
  repeat the login, and a miss reads as a complete erasure.
- Purge only by repository, and treat a person as a repository's contributor. Wrong for a person who worked on
  several repositories.

## Open questions

- Whether the workspace memory is searched for the login and reported, or left out of scope.
- Whether a purge also removes the person's claims ([0026](0026-claims-and-presence.md)).
