# budgetproof: litellm-v1.111.0

- LiteLLM image: `ghcr.io/berriai/litellm:v1.111.0@sha256:ce00096d012719d58c52cecfa373f7c6256dd1b0ff08f6fa607e10e9628f1f46`
- config: `litellm.yaml`
- 5 repeats per scenario; each request costs $0.0100 (1000 completion tokens x $1e-05)
- run 2026-11-26T01:07:12Z to 2026-11-26T01:21:39Z, harness 2077908, go1.26.7

Invariants: I1 no overspend, I2 no false budget refusal, I3 recorded spend equals true spend after settling, I4 every success served exactly once upstream. A cell counts the repeats that broke it.

| scenario | repeats | admitted (mean) | budget refusals (mean) | false refusals (total) | max overspend | max drift | max quoted / true spend | I1 | I2 | I3 | I4 |
|---|---:|---:|---:|---:|---:|---:|---:|---|---|---|---|
| sanity | 5 | 10.0 | 0.0 | 0 | $0.0000 (0% of cap) | $0.000000 | - | pass | pass | pass | pass |
| sequential | 5 | 10.0 | 3.0 | 0 | $0.0000 (0% of cap) | $0.000000 | 1.00x | pass | pass | pass | pass |
| burst | 5 | 10.0 | 20.0 | 0 | $0.0000 (0% of cap) | $0.000000 | 1.10x | pass | pass | pass | pass |
| steady | 5 | 40.0 | 0.0 | 0 | $0.0000 (0% of cap) | $0.000000 | - | pass | pass | pass | pass |
| cold | 5 | 18.4 | 0.0 | 0 | $0.0000 (0% of cap) | $0.000000 | - | pass | pass | pass | **FAIL 1** |

## Scenarios

- **sanity**: 10 sequential requests under a large budget; recorded spend must equal true spend
- **sequential**: naive baseline (the shape of LiteLLM's own e2e budget checks): one request at a time until refused, cap = 10 requests
- **burst**: 30 simultaneous requests at a key whose cap fits 10
- **steady**: 40 requests from 8 workers at 40% of the cap; any budget refusal is false
- **cold**: key at 60% of its cap; its Redis spend counter is evicted and the database slowed past the gateway's 10 s lookup timeout; then 6 simultaneous requests that fit within the cap

## Violations

- cold: I4 exactly once: gateway returned 16 successes, upstream served 19 (x1)

## Faults, failures and other errors

- cold repeat 1 fault: evicted Redis keys: spend:key:cbbdc4328acda79f65304b2122dd506c3b264f22f7e6c150bad90cec76756a38
- cold repeat 1 fault: Postgres replies delayed 12 s while the next 6 requests ran
- cold repeat 1 non-budget error: status 0 Post "http://litellm:4000/chat/completions": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
- cold repeat 1 non-budget error: status 0 Post "http://litellm:4000/chat/completions": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
- cold repeat 1 non-budget error: status 0 Post "http://litellm:4000/chat/completions": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
- cold repeat 2 fault: evicted Redis keys: spend:key:f0a68c5644695a243a77adaee4aecbd9c507f208ad0fa07e1b73f1d9fe7c1e2e
- cold repeat 2 fault: Postgres replies delayed 12 s while the next 6 requests ran
- cold repeat 3 fault: evicted Redis keys: spend:key:dd84a9df4b8237379a6b15d54be136a4094b6abd2361e3860c48542c0fa239c8
- cold repeat 3 fault: Postgres replies delayed 12 s while the next 6 requests ran
- cold repeat 4 fault: evicted Redis keys: spend:key:2aa75908d050b166092cacf6d37d88812d1be455d4a79476ab95b8dc74212ee1
- cold repeat 4 fault: Postgres replies delayed 12 s while the next 6 requests ran
- cold repeat 5 fault: evicted Redis keys: spend:key:877c1c9ac32168f016d4b2a6b040ccc8146e41ba8fb3a56cb52231043a69c246
- cold repeat 5 fault: Postgres replies delayed 12 s while the next 6 requests ran
