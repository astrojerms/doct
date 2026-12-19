# Preserve the queue during migration

Workers share an append-only log. Each claim says which worker owns a job
and when that claim expires. Losing a claim could make two workers run the
same job. We need a durable record that we can check before restarting a job.

## Choose a storage model

A database lets us check and update a claim in one transaction. Keeping the
log avoids a conversion, but recovery still has to replay every entry.

```doct-question
version: 1
id: storage
kind: single
prompt: Where should we keep claims?
option: sqlite One SQLite database per queue
option: log The existing append-only log
recommend: sqlite
```

```doct-question
version: 1
id: evidence
kind: multiple
prompt: Which checks should gate the switch?
option: replay Replay a copy of the old log
option: crash Restart a worker during a write
option: load Measure peak write latency
recommend: replay, crash
```

```doct-question
version: 1
id: priorities
kind: rank
prompt: Rank these goals, most important first.
option: speed Low write latency
option: safety No lost claims
option: cost Low storage cost
recommend: safety, speed, cost
```

## Switch writers

We'll copy existing claims before stopping the old writer. Then we'll
compare claim counts and start the new writer. If the counts differ, we'll
restart the old writer instead.

```doct-question
version: 1
id: cutover
kind: approve
prompt: Is the proposed migration sequence acceptable?
recommend: no
```

```doct-question
version: 1
id: retries
kind: parameter
prompt: How many times should a worker retry a lock conflict?
type: integer
min: 0
max: 10
recommend: 3
```

```doct-question
version: 1
id: verified
kind: checklist
prompt: Which results have you verified?
option: counts Claim counts match
option: rollback The old writer can resume
```

```doct-question
version: 1
id: recovery
kind: clarify
prompt: What should happen to writes received during the copy?
```

## Run a trial

Use a separate queue for the first rehearsal so workers won't pick up real
jobs while we test recovery.

```doct-question
version: 1
id: name
kind: parameter
prompt: What should we call the trial queue?
type: text
recommend: incoming
```
