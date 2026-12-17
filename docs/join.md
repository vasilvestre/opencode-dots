# Join a team's dot as a worker

A team's dot runs on one machine, the **coordinator**. That server watches GitHub for the repositories the team
shares, decides what should run, and keeps one queue, one dashboard and one memory for everyone. It does not run
the work itself.

You join that server as a **worker**: your machine claims a job from the queue and runs the workflow there, on
your own `awf`, with your own agent CLI and your own GitHub account. Your GitHub token never leaves your machine.

Join a server to share the team's automations instead of running your own copy on each machine, to let your
machine take part of the queue so the work does not all run on one server, and to read the shared dashboard for
the repositories where you can push. Without a server, a dot runs on your machine alone and sees only the
repositories you list there.

This page is for the developer who joins. The owner reads [remote.md](remote.md) and [team-ui.md](team-ui.md).

## What the owner gives you

Ask the owner of the coordinator for two things:

- the **worker entry**, an HTTPS address ending in `/worker`, for example `https://hub.example/worker`;
- a **worker token** starting with `dwt_`, printed once. It names your GitHub login and the repositories you
  may serve. It lives 30 days by default, and `bin/worker-token revoke ID` on the coordinator ends it at once.

You never send the owner a GitHub token.

## What you need

- `git`, `gh` logged in as you, `jq`, Go, `awf`, and an agent CLI (`opencode` or `claude`) logged in with your
  own account.
- A clone of this repository. The units point at the folder where you keep it: `bin/dots-units` writes your
  path. The examples below assume `~/projects/perso/opencode-dots`.

`gh auth login` is the identity the dot publishes with. A comment it posts, a branch it pushes, a pull request
it opens appear under your account. The token stays in your `gh` configuration.

## Set up your machine

1. Clone, build and write `.env` in local mode:

   ```bash
   git clone <this repository> ~/projects/perso/opencode-dots
   cd ~/projects/perso/opencode-dots
   make hooks
   make go-build
   bin/configure --opencode=local --gh=local --awf=local --awf-gh=local
   ```

2. Declare the repositories you serve. Copy the example and list them. The worker reads this file to choose the
   agent when a repository leaves the choice open ([workers.md](workers.md)):

   ```bash
   cp repos.example.yaml repos.yaml
   $EDITOR repos.yaml
   make repos
   ```

   Where your checkouts live is in `~/.config/dots/paths` ([paths.md](paths.md)). A repository with no entry is
   cloned under `WORK_ROOT` on its first run.

3. Put the worker token on a private file:

   ```bash
   mkdir -p ~/.config/dots
   printf '%s\n' 'dwt_...' > ~/.config/dots/worker-token
   chmod 600 ~/.config/dots/worker-token
   ```

4. Point the worker at the coordinator:

   ```bash
   printf 'DOTS_WORKER_URL=%s\n' 'https://hub.example/worker' > ~/.config/dots/worker.env
   ```

5. Install the units:

   ```bash
   bin/dots-units install --role worker --prune
   bin/dots-units status
   ```

   The `worker` role runs `dots-awf` (the local `awf serve`), `dots-worker`, and the timer `dots-tick`. It
   installs `dots-worker` only once `~/.config/dots/worker.env` sets `DOTS_WORKER_URL`.

## Check it works

```bash
bin/worker -once        # claim what is pending on the coordinator, run it, then stop
bin/dots show last      # the last run, step by step
bin/dots-units status
```

Your local dashboard is on <http://127.0.0.1:8099>. Only you reach it: it is the owner of your own machine.

## Analysis first: held items

A repository can have a ceiling of `propose`. The dot analyses and prepares the comment or the patch, and
publishes nothing. The record lands in your state under `state/held/`, with the prepared text as its artifact.

Open the Autonomy page of your local dashboard, read the artifact, then press Release. The `publish-held`
workflow runs on your machine and publishes exactly what was prepared, once, with your account. Nothing is
released without your click. [autonomy-view.md](autonomy-view.md) lists what the page shows.

## What you do not see

- The coordinator's dashboard: its Autonomy page, its settings and its other repositories. You see the shared
  dashboard only as a visitor, if the owner gave you SSH access to it ([team-ui.md](team-ui.md)).
- Other developers' repositories and jobs. Your token lists the repositories you serve.
- The jobs of a repository you do not serve. When two workers serve the same repository, the first one to
  claim takes the job; a job does not yet name the developer it is for.

## Next:

```bash
bin/worker -once
bin/dots show last
```
