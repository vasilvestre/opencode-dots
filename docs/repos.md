# The list of repositories



One file says which repositories the dot works on and what it does on each:
`repos.yaml`. The names are private and this repository is public, so it is
gitignored and only `repos.example.yaml` is versioned:

```bash
go build -o bin/repos ./cmd/repos
cp repos.example.yaml repos.yaml   # first install only
$EDITOR repos.yaml      # one block per repository
make repos              # writes awf-gh.yaml, tend.list, repos.map and sync.map
make configure          # fits awf_url and state_path to local or docker mode
```

A repository block holds feature keys: `review`, `reply`, `fix_issue`, `fix_ci`
(the watcher rules), `showcase`, `tend`, `checkout`, `sync` and `provider`. `showcase` runs `showcase-repo` on every default-branch push; `showcase: {agent: true}` adds an agent step that refreshes the README from the GitHub data the shell step fetched. `defaults`
supply values to every repository that enables a feature (they never switch one
on), and a `profiles` entry bundles keys a repository takes with `use`.
`bin/repos features` lists the keys with what each does.

The `settings:` block holds what is the same for every repository: `max_per_run`,
`max_running`, `dot_id`, `executors`, `trust` and `delegates`. `max_per_run`
caps the items one watcher pass takes; `max_running` caps the runs in flight on
the watcher's awf server, across passes, and counts runs any tool started
(awf-gh, tend, the dashboard). Leave `max_running` empty for no limit. `delegates` names the GitHub
logins whose `/dots take` counts, and whose branches the dot may push, when the
token belongs to a bot account instead of the owner; `bin/repos` hands the list
to `review-pr` as its `delegates` input, joined by commas, and adds the `command`
rule that starts a review from a `/dots take`, with the same logins as
`only_authors`. Leave it empty and the token's own login is the only one, as
before. See
[ADR 0067](../ADR/0067-the-delegates-of-settings-speak-for-the-owner.md).

`awf-gh.yaml`, `tend.list`, `repos.map` and `sync.map` are generated: do not edit
them. The dashboard validates `repos.yaml` when it saves it, refuses a file that
would not generate, and rewrites the four files. `make configure` regenerates
`awf-gh.yaml` with the `awf_url` and `state_path` that fit local or docker mode.

The importer that built the first `repos.yaml` from the four hand-written files is gone: the
migration is done (see git history before this change). See [ADR 0022](../ADR/0022-repos-yaml-is-the-source-of-truth.md).
