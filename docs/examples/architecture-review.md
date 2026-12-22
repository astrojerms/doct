# Compare the queue read paths

Should the queue query storage directly or check a cache first? Compare a
revision of this design with the current one before choosing a rollout plan.

## Request path

<!-- id: queue-architecture -->
```d2
direction: right
client: Client
worker: Worker
cache: Cache
store: Storage
client -> worker: Read
worker -> cache: Lookup
cache -> store: Miss
```

## Budget

<!-- id: queue-budget -->
```math
T_{read} = T_{cache} + \frac{T_{store}}{R}
R = \sqrt{x^{2} + y^{2}}
```

## Measurements

<!-- id: queue-latency -->
```chart-csv
id,label,value
hit,Cache hit,12
miss,Cache miss,28
```

<!-- id: queue-delta -->
```chart-json
[
  {"id": "median", "label": "Median change (ms)", "value": -4},
  {"id": "tail", "label": "95th percentile change (ms)", "value": 7}
]
```

## Request and response

<!-- id: queue-api -->
```openapi
{
  "openapi": "3.1.0",
  "info": {"title": "Queue", "version": "1"},
  "paths": {
    "/reads": {
      "post": {
        "summary": "Read a job",
        "requestBody": {
          "content": {"application/json": {"example": {"job": 42}}}
        },
        "responses": {
          "200": {
            "description": "Found",
            "content": {
              "application/json": {
                "examples": {"cacheHit": {"value": {"job": 42, "cached": true}}}
              }
            }
          }
        }
      }
    }
  }
}
```

## Operator wireframe

<!-- id: queue-panel -->
![Queue status panel, including the attempt counter and time remaining](img/queue.svg)

Which evidence should the operator see when the cache misses?
