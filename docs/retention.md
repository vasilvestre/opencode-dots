# Retention

`bin/prune-state [--days N] [--apply]` deletes the folders of finished runs older than N days (90 by
default, `PRUNE_DAYS`). It is a dry run until `--apply`.

It removes `reviews/pr<N>-<sha>`, `replies/pr<N>` and `fix/<owner>/<repo>/issue-<K>`, by the folder's own
modification time. It never touches held records, tend lessons and memory, the workspace, the databases or
the logs.

This is retention by age, not a purge of one repository or person. `review-pr` and `reply-pr` now write a
`repo` file into every run folder they create, and `bin/repo-move forget` uses it to delete a repository's
folders. Folders made before that carry no repository, so only age removes them. `bin/prune-state --apply` also deletes the model-call rows of the evidence export that are older than the same
number of days. `bin/evidence-export OWNER/REPO` lists them ([ADR 0065](../ADR/0065-evidence-export-lists-what-a-repository-sent.md)):
the model, the provider and the size and hash of each agent step's prompt file, never the text. A purge by
person is not built.
