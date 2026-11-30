# Retention

`bin/prune-state [--days N] [--apply]` deletes the folders of finished runs older than N days (90 by
default, `PRUNE_DAYS`). It is a dry run until `--apply`.

It removes `reviews/pr<N>-<sha>`, `replies/pr<N>` and `fix/<owner>/<repo>/issue-<K>`, by the folder's own
modification time. It never touches held records, tend lessons and memory, the workspace, the databases or
the logs.

This is retention by age, not a purge of one repository or person. `reviews/` and `replies/` are keyed by
pull request number, not by repository, so a per-repository erasure cannot be done from the paths. That needs
the repository written into each run folder first, and an ADR.
