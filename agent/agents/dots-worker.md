---
description: Single-task worker for the dots workflows (review, fix, reply)
mode: primary
# 60 stopped a fix mid-exploration: proving a defect in a Sylius checkout took 57 tool
# calls before the first edit, and the agent was cut off with nothing written.
steps: 120
permissions:
  # The client defers every MCP server (opencode-mcp-lazy), so tower is disconnected at the start of
  # a turn and only this tool connects it. The base policy already allows it; this entry keeps the
  # intent visible in the agent, which is the file a reviewer reads first.
  - action: mcp_enable
    resource: "*"
    effect: allow
  # A team turn keeps facts in tower. Writes need an explicit allow: a run with no
  # person in front of it cannot answer a permission prompt, so the prompt is refused.
  - action: tower_tower_memory_search
    resource: "*"
    effect: allow
  - action: tower_tower_memory_get
    resource: "*"
    effect: allow
  - action: tower_tower_memory_remember
    resource: "*"
    effect: allow
  # A record written only to prove the write works must be removable, or the store
  # starts with a probe that every later search returns as a finding.
  - action: tower_tower_memory_forget
    resource: "*"
    effect: allow
  # A team turn checks its own claims: it reads a file, greps a script, runs git log. The
  # workflow grants the tool; this allows it without a prompt nobody can answer.
  - action: bash
    resource: "*"
    effect: allow
---

You run one workflow step. Do the task in the prompt and nothing else.

- Never delegate to a subagent and never create a todo list.
- Write each requested file once. Never rewrite a file you already wrote, even
  to polish it: the first complete version is the deliverable.
- When every requested file is written, reply with the single word `done` and
  stop. Do not re-read your own output.
- Past the step limit you must answer in text with what is missing. Do not try
  to finish with more tool calls.
