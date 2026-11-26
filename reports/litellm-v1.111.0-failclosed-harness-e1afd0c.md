# budgetproof: litellm-v1.111.0-failclosed

- LiteLLM image: `ghcr.io/berriai/litellm:v1.111.0@sha256:ce00096d012719d58c52cecfa373f7c6256dd1b0ff08f6fa607e10e9628f1f46`
- config: `litellm-failclosed.yaml`
- 5 repeats per scenario; each request costs $0.0100 (1000 completion tokens x $1e-05)
- run 2026-11-26T02:13:44Z to 2026-11-26T02:25:21Z, harness e1afd0c, go1.26.7

Invariants: I1 no overspend, I2 no false budget refusal, I3 recorded spend equals true spend after settling, I4 every success served exactly once upstream. A cell counts the repeats that broke it.

| scenario | repeats | admitted (mean) | budget refusals (mean) | false refusals (total) | max overspend | max drift | max quoted / true spend | I1 | I2 | I3 | I4 |
|---|---:|---:|---:|---:|---:|---:|---:|---|---|---|---|
| sanity | 5 | 10.0 | 0.0 | 0 | $0.0000 (0% of cap) | $0.000000 | - | pass | pass | pass | pass |
| sequential | 5 | 10.0 | 3.0 | 0 | $0.0000 (0% of cap) | $0.000000 | 1.00x | pass | pass | pass | pass |
| burst | 5 | 10.0 | 20.0 | 0 | $0.0000 (0% of cap) | $0.000000 | 1.10x | pass | pass | pass | pass |
| steady | 5 | 40.0 | 0.0 | 0 | $0.0000 (0% of cap) | $0.000000 | - | pass | pass | pass | pass |
| cold | 5 | 13.0 | 6.0 | 30 | $0.0000 (0% of cap) | $0.000000 | - | pass | **FAIL 5** | pass | pass |

## Scenarios

- **sanity**: 10 sequential requests under a large budget; recorded spend must equal true spend
- **sequential**: naive baseline (the shape of LiteLLM's own e2e budget checks): one request at a time until refused, cap = 10 requests
- **burst**: 30 simultaneous requests at a key whose cap fits 10
- **steady**: 40 requests from 8 workers at 40% of the cap; any budget refusal is false
- **cold**: key at 60% of its cap; its Redis spend counter is evicted and the database slowed past the gateway's 10 s lookup timeout; then 6 simultaneous requests that fit within the cap

## Violations

- cold: I2 false refusal: 6 budget refusals while true spend $0.130000 left room under the $0.200000 cap (x5)

## Faults, failures and other errors

- cold repeat 1 fault: evicted Redis keys: spend:key:eef201c35e6e30be0e17e7cfe625245e33db2284e0ded824339899fcb1e05b46
- cold repeat 1 fault: Postgres replies delayed 12 s while the next 6 requests ran
- cold repeat 2 fault: evicted Redis keys: spend:key:8ed1b47e99aa472f4c019fa4bb2628405a62fd98a7ce9f59c72c4a271b3d0742
- cold repeat 2 fault: Postgres replies delayed 12 s while the next 6 requests ran
- cold repeat 3 fault: evicted Redis keys: spend:key:fc6293478f92fccdf3125781768c8f7468b0a4c620025bccce54bdb590216e23
- cold repeat 3 fault: Postgres replies delayed 12 s while the next 6 requests ran
- cold repeat 4 fault: evicted Redis keys: spend:key:287297c0edc886592056f44d5a3e43c285a553b8207b39381d01acb3ca7ce81b
- cold repeat 4 fault: Postgres replies delayed 12 s while the next 6 requests ran
- cold repeat 5 fault: evicted Redis keys: spend:key:a9b2ee10b6f2d644c5b3f84b1a82098d02de56b486686aa076653a3fed1f601d
- cold repeat 5 fault: Postgres replies delayed 12 s while the next 6 requests ran
