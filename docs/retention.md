# Retention

`bin/prune-state [--days N] [--apply]` deletes the folders of finished runs older than N days (90 by
default, `PRUNE_DAYS`). It is a dry run until `--apply`.

It removes `reviews/pr<N>-<sha>`, `replies/pr<N>` and `fix/<owner>/<repo>/issue-<K>`, by the folder's own
modification time. It never touches held records, tend lessons and memory, the workspace, the databases or
the logs.

This is retention by age, not a purge of one repository or person. `review-pr` and `reply-pr` now write a
`repo` file into every run folder they create, and `bin/repo-move forget` uses it to delete a repository's
folders. A folder made before that carries no `repo` file: `bin/repo-move forget` deletes it too when its
pull request number sits in a held or released record, or a fix folder, of the repository; otherwise only
age removes it (`docs/dots.md`). A purge by person and an evidence export are not built.
