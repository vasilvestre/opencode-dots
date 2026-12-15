# Verify: try a fix before a person reads it

An agent that edits code cannot run the application. Two diffs written without that check looked right and did
nothing when they were tried. `verify` closes the gap: after the agent stops, a shell step runs the repository's own
script on the patched tree, and the result goes into the pull request text and the answer, next to the diff the
person is asked to release.

It is opt-in per repository. It never blocks a run: a verification that still fails after its attempts is information for a person, shown next to the diff, not a stop.

## Turn it on

```yaml
repos:
  acme/webapp:
    verify: true                      # or {command: .dots/verify, timeout: 1200, rounds: 3}
```

`bin/repos features` lists the key. Without it nothing changes.

`unchanged: true` verifies a run that changes no file. A ticket that only asks to check something has no diff to
try, so the step used to stop at `verify: no change to verify`; with this key the agent's `checks.json` is enough
and the browser run becomes the whole proof. Leave it out for a repository where an unchanged run proves nothing,
which is the default.

The block reaches a run by two ways, and both matter: `bin/run` replays it from `tend.list`, and the launcher in the
dashboard reads it from the same file, because the page posts to awf directly.

## What runs

1. `fix-issue` runs the agent as before. When `verify` is set the agent is also told (prompts/fix-issue-verify.md) to
   add a regression test in the repository's `tests/` and to write `checks.json`: at most five browser checks,
   `{"url": "/path", "contains": "...", "not_contains": "...", "status": 200}`.
2. The `verify` step calls `bin/verify-run` with the checkout, a result folder, and the checks.
3. `bin/verify-run` exports the patched tree (tracked and new files that are not ignored, no `.git`), takes the
   script from **HEAD of the checkout, never the patched copy**, so an edit to the script does not run on the worker,
   (or reads it from the path `command` gives when that path is outside the repository), and runs it with
   `DOTS_VERIFY_OUT` (a folder for screenshots and logs), `DOTS_VERIFY_CHECKS` (the cleaned checks)
   and `DOTS_VERIFY_TIMEOUT`.
4. `verify.json` (`pass`, `fail`, `unchecked`, `timeout`, `abandoned` or `skip`), `report.md` and `verify.log` are written. The report is added to
   `fix.md` (the pull request body, and the held `open-pr` record) and a line to `answer.md`.

A repository with no script at its base gets `skip`, and a run with no change gets nothing.

## The loop

A verification that **fails** sends the agent back to its own edits. The `verify_next` step writes
`verify-feedback.md` (the attempt number and the report: the failing check, the log, the page that did not match)
and goes back to `route`, which runs the agent again on the same checkout. The prompt tells it to find the cause in
that report and fix it there rather than start over, and to rewrite `fix.md`, `answer.md`, `worklog.md` and
`checks.json`. Then `verify` runs again. It stops at a pass, or after `rounds` attempts in all (default 3, at most 5),
and keeps the last report, a single one, in the pull request text.

- It also goes back when the verification is `unchecked` (the script exits 78: no test ran and no check was given, a
  pass that proves nothing) and when it is `abandoned` (the agent edited the checkout and stopped before writing
  `fix.md`: nothing is run, and the report asks it to finish).
- A `timeout` is not retried: it points at the machine or the script, not at the change.
- A `skip` (no script) ends the loop at once.
- Each round costs one agent run and one verification. On a shop stack that is about a minute of
  verification once the caches are warm, and a few cents of model time.
- The classification is not redone: the loop re-enters at `route`, after it.
- With `rounds: 1` there is no retry, and a failed report is only added to the pull request text.

## The script a repository provides

`.dots/verify` is the repository's own file, so it knows how to start its stack. It runs in the exported tree with no
network guarantee: it may use docker and a browser. It should leave the machine as it found it (stop what it
started), and exit 0 when everything held. What it does with `DOTS_VERIFY_CHECKS` is its business; the usual use is to
open each URL in a headless browser and compare the page. The tests the agent wrote run through it, so the script is
where they are run in a container.

A project that should not carry our tooling keeps the script here instead: set `command` to an absolute path, or one
starting with `~`, and `bin/verify-run` reads that file from this machine rather than from the repository's HEAD.
`example-org/example-repo` does this, with `deploy/verify/example-org__example-repo/verify`. Two things follow. The file is not
versioned with the project, so it changes with the dot, and a worker runs it only if the same path holds the same
file. And the agent cannot edit it at all, which the HEAD rule gives for a script inside the tree.

A missing file is a `skip`, like a repository with no script.

The export holds only tracked and unignored files: no `vendor/`, no built assets. A stack that must be installed
therefore cannot live in it. `bin/verify-run` also exports `DOTS_VERIFY_SOURCE`, the checkout the run works on, which
keeps its dependencies between rounds; a script whose app needs an install points its stack there and says so in its
report. `example-org/example-repo` runs `ddev` in that checkout, logs in to the admin with the fixture account, and
screenshots each page it checks.

The script is trusted code that you wrote. The tests and checks the agent adds are not: run them in a container.

## Where it runs

`bin/verify-run` runs the script on the machine that runs the workflow: a workstation, or a worker with docker. For a
microVM or another host, set `DOTS_VERIFY_RUNNER` to a command. It is called as

```
$DOTS_VERIFY_RUNNER TREE SCRIPT OUTDIR TIMEOUT CHECKS
```

and must run `SCRIPT` in `TREE` with `DOTS_VERIFY_OUT`, `DOTS_VERIFY_CHECKS` and `DOTS_VERIFY_TIMEOUT` set, then exit
with its status. The contract uses only a directory in and a directory out, so nothing in it assumes this host.

The `sandbox` key is a different tool: it runs a unit test in a throwaway container with no network before any
push, and can fail the push. `verify` needs services and a browser, so it cannot use that container as it is.

## What it does not do

- It does not judge the result. A wrong check written by the agent fails the verification, and a person sees it.
- It runs one script at a time, on one machine. There is no pool of workers for it yet.
