# 0076. the repos page reconciles instances

- Status: accepted
- Date: 2026-12-14
- Supersedes: none
- Superseded by: none

## Context

The Repos view reads two local files through the dashboard: `repos.yaml` for the rows and their
switches, and the generated `awf-gh.yaml` for the rules and the seen pull requests. On a workstation
that is a worker of a server ([0042](0042-workstations-are-workers-of-an-instance.md),
[0048](0048-workers-pull-jobs-from-a-queue.md)), the server's repositories are in neither file. A
person who adds a repository on the server opens the local Repos view and sees nothing. The
repository is not missing: it is configured on the other instance, and that instance watches it.

Two places show a trace today, and neither answers the question:

- the Projects card on Home lists the repositories the local worker serves, from
  `~/.config/dots/served`, but it does not say which instance owns them;
- the server's own dashboard, through its loopback tunnel, shows its configuration, but the person
  has to know which instance to open.

Dots do not share configuration ([0045](0045-dots-do-not-talk-to-each-other.md)). There is no file
to read and no list to copy. The page has to merge what each side says at read time, and it has to
say where each row comes from.

## Decision

The dashboard builds the Repos list from three sources, merged by `owner/repo`:

1. the local `repos.yaml`, which stays the editable source of truth on this machine
   ([0022](0022-repos-yaml-is-the-source-of-truth.md), [0024](0024-control-plane-database.md));
2. the repositories the local worker serves, read from `~/.config/dots/served`, the topics of its
   token ([0058](0058-workers-follow-repositories-they-choose.md));
3. the repository names each instance named in `settings.executors` answers through its dashboard,
   at the address `DOTS_EXECUTOR_DASHBOARDS` gives for it, over the existing tunnel.

The server does the merge, not the browser. Each row carries an `origins` list whose entries are
`local`, `worker` or an instance name.

The view marks the origin visually. A row shows one small chip per origin. A row that exists only on
a remote instance is muted, its switches are disabled, a title names the owning instance, and a link
opens that instance's dashboard. A local row keeps today's look. A repository present on two
instances gets a warning chip, `watched twice`, the same fact `bin/watchers` reports.

The view reads remotes and never writes them. A switch edits the local `repos.yaml` alone
([0004](0004-dashboard-edits-local-config.md)). Changing a remote repository happens on that remote.
`bin/repos` keeps generating the local files and reads no remote: the merge exists for the page.

A remote read has a two second timeout and no retry. An instance that does not answer leaves its
rows out and is named as unreachable in the list header. The page never waits on a remote to finish
rendering. In the first version a remote row shows a name and an origin only. When the remote also
answers `/api/repos/config` to this caller, its features may be shown read-only; the page does not
depend on that answer.

## Consequences

One page answers "where is this repository configured, and which dot acts on it". The overlap that
`bin/watchers` finds after the fact is visible before the first double dispatch.

The page gains a runtime dependency on the tunnels: a stopped tunnel shows its rows as absent, and a
stale answer shows a repository that was removed. The list is a snapshot, not a cache with an age.
The merge also adds code to a view that was a straight read of two files.

A visitor sees remote names only through the existing visibility rules
([0046](0046-the-visitor-brings-their-own-token.md)): the server filters the merged rows with the
same rule it applies to local ones. Names cross the tunnel, never a token or a secret. The loopback
tunnels stay read-only, and a remote that refuses `/api/repos/config` still yields names.

This rules out a global instance switcher that shows one instance at a time, because it would hide
the overlap the person needs to see. It also rules out writing a remote row from this page.

## Alternatives

- Copy the server's `repos.yaml` into the local one: rejected by
  [0045](0045-dots-do-not-talk-to-each-other.md), and the local watcher would dispatch every event a
  second time.
- Show only the worker's served list: rejected, because a worker token can be narrower than its
  instance's list, and the list does not say which instance owns a repository.
- Open the other dashboard and document it: rejected, that is what the person tried, and the page
  still said nothing.
- Add an instance switcher: rejected, it hides the one fact the page must show, that two dots know
  the same repository.
