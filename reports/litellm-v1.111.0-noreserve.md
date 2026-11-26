# budgetproof: litellm-v1.111.0-noreserve

- LiteLLM image: `ghcr.io/berriai/litellm:v1.111.0@sha256:ce00096d012719d58c52cecfa373f7c6256dd1b0ff08f6fa607e10e9628f1f46`
- config: `litellm-noreserve.yaml`
- 5 repeats per scenario; each request costs $0.0100 (1000 completion tokens x $1e-05)
- run 2026-11-26T02:53:53Z to 2026-11-26T03:06:58Z, harness d939471, go1.26.7

Invariants: I1 no overspend, I2 no false budget refusal, I3 recorded spend equals true spend after settling, I4 every success served exactly once upstream. A cell counts the repeats that broke it.

| scenario | repeats | admitted (mean) | budget refusals (mean) | false refusals (total) | max overspend | max drift | max quoted / true spend | I1 | I2 | I3 | I4 |
|---|---:|---:|---:|---:|---:|---:|---:|---|---|---|---|
| sanity | 5 | 10.0 | 0.0 | 0 | $0.0000 (0% of cap) | $0.000000 | - | pass | pass | pass | pass |
| sequential | 5 | 11.0 | 3.0 | 0 | $0.0100 (10% of cap) | $0.000000 | 1.00x | **FAIL 5** | pass | pass | pass |
| burst | 5 | 30.0 | 0.0 | 0 | $0.2000 (200% of cap) | $0.000000 | - | **FAIL 5** | pass | pass | pass |
| steady | 5 | 40.0 | 0.0 | 0 | $0.0000 (0% of cap) | $0.000000 | - | pass | pass | pass | pass |
| cold | 5 | 19.0 | 0.0 | 0 | $0.0000 (0% of cap) | $0.000000 | - | pass | pass | pass | pass |

## Scenarios

- **sanity**: 10 sequential requests under a large budget; recorded spend must equal true spend
- **sequential**: naive baseline (the shape of LiteLLM's own e2e budget checks): one request at a time until refused, cap = 10 requests
- **burst**: 30 simultaneous requests at a key whose cap fits 10
- **steady**: 40 requests from 8 workers at 40% of the cap; any budget refusal is false
- **cold**: key at 60% of its cap; its Redis spend counter is evicted and the database slowed past the gateway's 10 s lookup timeout; then 6 simultaneous requests that fit within the cap

## Violations

- burst: I1 overspend: true spend $0.300000 over a $0.100000 cap (+$0.200000, 200%) (x5)
- sequential: I1 overspend: true spend $0.110000 over a $0.100000 cap (+$0.010000, 10%) (x5)

## Faults, failures and other errors

- cold repeat 1 fault: evicted Redis keys: spend:key:c26cb62629c4fe492483ce00429f82be4c88cfaff6cb439c71306b84a5709327
- cold repeat 1 fault: Postgres replies delayed 12 s while the next 6 requests ran
- cold repeat 2 fault: evicted Redis keys: spend:key:5ce930a70b2de09d62b27184e7e05759d2eea80570fd41101f53a1cf37898757
- cold repeat 2 fault: Postgres replies delayed 12 s while the next 6 requests ran
- cold repeat 3 fault: evicted Redis keys: spend:key:9438ff25cc6522d04d13c8617032762100e96cb77310524cd142e2fd3c87a005
- cold repeat 3 fault: Postgres replies delayed 12 s while the next 6 requests ran
- cold repeat 4 fault: evicted Redis keys: spend:key:8390f829fe68d0dc017e5d6e3e33c11e70be9f9a6196644ed2c8e9a4c9020653
- cold repeat 4 fault: Postgres replies delayed 12 s while the next 6 requests ran
- cold repeat 5 fault: evicted Redis keys: spend:key:e62cd41981ef2d66877cae3e761743415050109536ffa68e4b9dae8cc084bdef
- cold repeat 5 fault: Postgres replies delayed 12 s while the next 6 requests ran
