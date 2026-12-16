# 0079. A polite release does not spend an attempt

- Status: accepted
- Date: 2026-12-16
- Supersedes: 0064
- Superseded by: none

This record changes one rule of [0064](0064-a-stopped-worker-gives-its-job-back.md): a release no longer counts
as an attempt. Everything else in 0064 stays.

## Context

0064 made a worker that stops on purpose release its job instead of failing it. The queue counts every claim in
`attempts` and fails a job after three claims without finishing, so a job that kills its worker cannot loop
forever. That rule treated a polite release and an expired lease the same way.

They are not the same. A release says the worker was restarted or rebooted while the job was healthy. A reboot
twice in a row spent two of the three attempts before the job had done anything wrong, and the third release ended
the job as `failed` with "gave up after 3 attempts". A long run could also reach its last claim, pass its two
minute lease while finishing, and then have `Release` call `settle()` first and fail the job instead of giving it
back.

## Decision

`Release` puts the job back to `pending` and decrements `attempts` when it is above zero, undoing the claim that
released it. It no longer calls `settle()`: a worker reporting honestly that it stopped must not be failed by that
report. An expired lease still counts an attempt, and a job whose leases expire `MaxAttempts` times still ends
`failed` with the same note.

## Consequences

A worker can be restarted repeatedly without spending the job's attempts, and a run whose last lease expired while
it was finishing can still give its job back. Only a worker that vanishes without reporting keeps spending
attempts. The jobs table needs no new column; the existing `MaxAttempts` and the tests for released jobs change.

## Alternatives

**Keep counting releases but raise the cap.** A busy machine would still fail healthy jobs, only later.

**Do not call `settle()` but keep the attempt.** Three reboots would still end a healthy job.

**Never count expired leases.** A job that kills its worker on start would loop forever.
