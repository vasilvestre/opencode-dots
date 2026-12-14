# mail

Read the day's mail into one JSON file, so a recap step can read a file instead of
the agent driving the mail client. `mail-fetch` never sets a flag and never sends.

Prerequisites: `himalaya` v3 with an account configured, `jq`, and a token the
account can read without a terminal (a token command in `~/.config/himalaya/config.toml`
works under systemd; a keyring does not).

## Run it by hand first

```sh
cp extensions/mail/env.example ~/.config/dots/ext/mail/env
vi ~/.config/dots/ext/mail/env        # MAIL_ACCOUNTS
extensions/mail/bin/mail-fetch
jq -r '.accounts[] | "\(.account) \(.messages|length) message(s) \(.error // "")"' state/mail/latest.json
wc -c state/mail/latest.json
```

A day of mail that fits in roughly 200 KB is comfortable for an agent step. If it is
several MB, lower `MAIL_MAX` and keep only a subject-and-from list for the rest.

## Data shape

```json
{"generated_at":"...","query":"date:2026-12-12..","accounts":[
  {"account":"work","messages":[
    {"id":"...","subject":"...","date":"...","flags":[],"hasAttachment":false,
     "from":["Name <name@example.org>"],"body":"...","truncated":false}]},
  {"account":"personal","error":"..."}]}
```

An account that fails is recorded with `error`; the script exits 1 only when no
account answered, so the tick line logs a real failure instead of a silent empty file.

## Schedule

`tick.tasks` holds the line, commented until the workflow exists. The recap itself is
a `mail-recap` workflow: fetch, an agent that writes a draft, and no send step. A
sending step is a separate decision, behind the publish gate.
