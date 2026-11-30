# Verify: try a fix before a person reads it

An agent that edits code cannot run the application. Two diffs written without that check looked right and did
nothing when they were tried. `verify` closes the gap: after the agent stops, a shell step runs the repository's own
script on the patched tree, and the result goes into the pull request text and the answer, next to the diff the
person is asked to release.

It is opt-in per repository and never blocks a run: a failed verification is information for a person, not a stop.

## Turn it on

```yaml
repos:
  acme/webapp:
    verify: true                      # or {command: .dots/verify, timeout: 1200}
```

`bin/repos features` lists the key. Without it nothing changes.

## What runs

1. `fix-issue` runs the agent as before. When `verify` is set the agent is also told (prompts/fix-issue-verify.md) to
   add a regression test in the repository's `tests/` and to write `checks.json`: at most five browser checks,
   `{"url": "/path", "contains": "...", "not_contains": "...", "status": 200}`.
2. The `verify` step calls `bin/verify-run` with the checkout, a result folder, and the checks.
3. `bin/verify-run` exports the patched tree (tracked and new files that are not ignored, no `.git`), takes the
   script from **HEAD of the checkout, never the patched copy**, so an edit to the script does not run on the worker,
   and runs it with `DOTS_VERIFY_OUT` (a folder for screenshots and logs), `DOTS_VERIFY_CHECKS` (the cleaned checks)
   and `DOTS_VERIFY_TIMEOUT`.
4. `verify.json` (`pass`, `fail`, `timeout` or `skip`), `report.md` and `verify.log` are written. The report is added to
   `fix.md` (the pull request body, and the held `open-pr` record) and a line to `answer.md`.

A repository with no script at its base gets `skip`, and a run with no change gets nothing.

## The script a repository provides

`.dots/verify` is the repository's own file, so it knows how to start its stack. It runs in the exported tree with no
network guarantee: it may use docker and a browser. It should leave the machine as it found it (stop what it
started), and exit 0 when everything held. What it does with `DOTS_VERIFY_CHECKS` is its business; the usual use is to
open each URL in a headless browser and compare the page. The tests the agent wrote run through it, so the script is
where they are run in a container.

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

- It does not retry: a failed verification is not sent back to the agent. A second round with the failure output is the
  next step.
- It does not judge the result. A wrong check written by the agent fails the verification, and a person sees it.
- It runs one script at a time, on one machine. There is no pool of workers for it yet.
