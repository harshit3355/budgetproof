# budgetproof: litellm-v1.104.2

- LiteLLM image: `ghcr.io/berriai/litellm:v1.104.2@sha256:3d88bd757134a00e8c00237b85a021ab1f6d54abb9c1df750f411dbe7256a500`
- config: `litellm.yaml`
- 5 repeats per scenario; each request costs $0.0100 (1000 completion tokens x $1e-05)
- run 2026-11-26T02:39:36Z to 2026-11-26T02:50:29Z, harness d939471, go1.26.7

Invariants: I1 no overspend, I2 no false budget refusal, I3 recorded spend equals true spend after settling, I4 every success served exactly once upstream. A cell counts the repeats that broke it.

| scenario | repeats | admitted (mean) | budget refusals (mean) | false refusals (total) | max overspend | max drift | max quoted / true spend | I1 | I2 | I3 | I4 |
|---|---:|---:|---:|---:|---:|---:|---:|---|---|---|---|
| sanity | 5 | 10.0 | 0.0 | 0 | $0.0000 (0% of cap) | $0.000000 | - | pass | pass | pass | pass |
| sequential | 5 | 10.0 | 3.0 | 0 | $0.0000 (0% of cap) | $0.000000 | 1.00x | pass | pass | pass | pass |
| burst | 5 | 10.0 | 20.0 | 0 | $0.0000 (0% of cap) | $0.000000 | 1.60x | pass | pass | pass | pass |
| steady | 5 | 40.0 | 0.0 | 0 | $0.0000 (0% of cap) | $0.000000 | - | pass | pass | pass | pass |
| cold | 5 | 19.0 | 0.0 | 0 | $0.0000 (0% of cap) | $0.020000 | - | pass | pass | **FAIL 1** | pass |

## Scenarios

- **sanity**: 10 sequential requests under a large budget; recorded spend must equal true spend
- **sequential**: naive baseline (the shape of LiteLLM's own e2e budget checks): one request at a time until refused, cap = 10 requests
- **burst**: 30 simultaneous requests at a key whose cap fits 10
- **steady**: 40 requests from 8 workers at 40% of the cap; any budget refusal is false
- **cold**: key at 60% of its cap; its Redis spend counter is evicted and the database slowed past the gateway's 10 s lookup timeout; then 6 simultaneous requests that fit within the cap

## Violations

- cold: I3 drift: recorded spend $0.170000 vs true $0.190000 (x1)

## Faults, failures and other errors

- cold repeat 1 fault: evicted Redis keys: spend:key:a1deeb083ae91ab857411ac170580c503bb12399ecbfbb84326e8974834d3acd
- cold repeat 1 fault: Postgres replies delayed 12 s while the next 6 requests ran
- cold repeat 2 fault: evicted Redis keys: spend:key:6a6bfe4de0132a00addd2d898dda8ab575330e82088be9220b00322b66ab5f3b
- cold repeat 2 fault: Postgres replies delayed 12 s while the next 6 requests ran
- cold repeat 3 fault: evicted Redis keys: spend:key:f4342bdcb54419d4fd3bda29651c849a4f213e916d89e542947252a1535862ad
- cold repeat 3 fault: Postgres replies delayed 12 s while the next 6 requests ran
- cold repeat 4 fault: evicted Redis keys: spend:key:cc2346d22bb105f2f504b0eaefa21a672c902c91cdbf780d6c8c198bc99ff68a
- cold repeat 4 fault: Postgres replies delayed 12 s while the next 6 requests ran
- cold repeat 5 fault: evicted Redis keys: spend:key:1af3f74244510ca2a47738f286a597d89a68b1ed7155200c6693223e736c250a
- cold repeat 5 fault: Postgres replies delayed 12 s while the next 6 requests ran
