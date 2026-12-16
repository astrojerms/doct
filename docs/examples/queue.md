# Recover a stalled job

A worker claims a job for 30 seconds. If the worker stops responding, put
that job back in the queue. **Only the current claim can finish the job.**

## What does the operator see?

<!-- id: panel -->
![Job 42 is running on its second attempt. Its claim expires in 18 seconds.](img/queue.svg)

<!-- id: actions -->
| Signal | Next action | Who acts? |
| --- | --- | --- |
| Claim expires | Return the job to the queue | Scheduler |
| Current worker finishes | Keep its result | Queue |
| Previous worker finishes | Discard its result | Queue |

## Which result wins?

Check the expiry (A) and compare the tokens (B) in the same transaction
that saves the result. Both checks must pass. A stale response must not
undo a later success.

```mermaid
flowchart LR
    %% id: verify
    %% edge: compare
    A[Check] --> B[Check]
    B --> Q{Current claim?}
    Q -->|yes| S[Save result]
    Q -->|no| D[Discard result]
```

<!-- id: guard -->
```go
func canFinish(current, offered string, expired bool) bool {
    if expired {
        return false
    }
    if current == "" {
        return false
    }
    return current == offered
}
```

## What crosses the wire?

Each claim gets a fresh token. A worker must send it back with its result.

```mermaid
sequenceDiagram
    %% id: claims
    participant W as Worker
    participant Q as Queue
    W->>+Q: Claim next job
    Note right of Q: Start timer
    Q-->>-W: Job 42 and token
    W->>Q: Result and token
    Q-->>W: Saved
```

## When is a job eligible again?

```mermaid
stateDiagram-v2
    %% id: lifetime
    state "In progress" as Busy
    [*] --> Queued
    Queued --> Busy: claim
    Busy --> Queued: timeout
    Busy --> [*]: finish
```

## What do we keep?

A queue can be empty. Each job belongs to exactly one queue.

```mermaid
erDiagram
    %% id: storage
    QUEUE ||--o{ JOB : contains
    QUEUE {
        int id PK
        string name
    }
    JOB {
        int id PK
        int queue_id FK
        string token
        timestamp expires_at
        int attempts
    }
```

**Review question:** Should we stop retrying after three attempts, or keep
trying until an operator intervenes?
