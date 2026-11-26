# budgetproof: litellm-v1.111.0-noreserve

- LiteLLM image: `ghcr.io/berriai/litellm:v1.111.0@sha256:ce00096d012719d58c52cecfa373f7c6256dd1b0ff08f6fa607e10e9628f1f46`
- config: `litellm-noreserve.yaml`
- 5 repeats per scenario; each request costs $0.0100 (1000 completion tokens x $1e-05)
- run 2026-11-26T01:57:11Z to 2026-11-26T02:11:05Z, harness e1afd0c, go1.26.7

Invariants: I1 no overspend, I2 no false budget refusal, I3 recorded spend equals true spend after settling, I4 every success served exactly once upstream. A cell counts the repeats that broke it.

| scenario | repeats | admitted (mean) | budget refusals (mean) | false refusals (total) | max overspend | max drift | max quoted / true spend | I1 | I2 | I3 | I4 |
|---|---:|---:|---:|---:|---:|---:|---:|---|---|---|---|
| sanity | 5 | 10.0 | 0.0 | 0 | $0.0000 (0% of cap) | $0.100000 | - | pass | pass | **FAIL 1** | pass |
| sequential | 5 | 11.0 | 3.0 | 0 | $0.0100 (10% of cap) | $0.110000 | 1.00x | **FAIL 5** | pass | **FAIL 2** | pass |
| burst | 5 | 30.0 | 0.0 | 0 | $0.2000 (200% of cap) | $0.000000 | - | **FAIL 5** | pass | pass | pass |
| steady | 5 | 40.0 | 0.0 | 0 | $0.0000 (0% of cap) | $0.400000 | - | pass | pass | **FAIL 3** | pass |
| cold | 5 | 19.0 | 0.0 | 0 | $0.0000 (0% of cap) | $0.010000 | - | pass | pass | **FAIL 1** | pass |

## Scenarios

- **sanity**: 10 sequential requests under a large budget; recorded spend must equal true spend
- **sequential**: naive baseline (the shape of LiteLLM's own e2e budget checks): one request at a time until refused, cap = 10 requests
- **burst**: 30 simultaneous requests at a key whose cap fits 10
- **steady**: 40 requests from 8 workers at 40% of the cap; any budget refusal is false
- **cold**: key at 60% of its cap; its Redis spend counter is evicted and the database slowed past the gateway's 10 s lookup timeout; then 6 simultaneous requests that fit within the cap

## Violations

- burst: I1 overspend: true spend $0.300000 over a $0.100000 cap (+$0.200000, 200%) (x5)
- cold: I3 drift: recorded spend $0.180000 vs true $0.190000 (x1)
- sanity: I3 drift: recorded spend $0.000000 vs true $0.100000 (x1)
- sequential: I1 overspend: true spend $0.110000 over a $0.100000 cap (+$0.010000, 10%) (x5)
- sequential: I3 drift: recorded spend $0.000000 vs true $0.110000 (x2)
- steady: I3 drift: recorded spend $0.000000 vs true $0.400000 (x2)
- steady: I3 drift: recorded spend $0.200000 vs true $0.400000 (x1)

## Faults, failures and other errors

- cold repeat 1 fault: before the fault the recorded spend was 0.060000, not 0.120000 (err <nil>)
- cold repeat 1 fault: evicted Redis keys: spend:key:13ae04e4301e26eaad44982ee9420c97d76e420428d2c0af99cd04944bde042e
- cold repeat 1 fault: Postgres replies delayed 12 s while the next 6 requests ran
- cold repeat 2 fault: evicted Redis keys: spend:key:95062512d82848976ee381e8a10d97f1d5ed06dd78922b3ea71eeaa416bdf8ac
- cold repeat 2 fault: Postgres replies delayed 12 s while the next 6 requests ran
- cold repeat 3 fault: before the fault the recorded spend was 0.000000, not 0.120000 (err <nil>)
- cold repeat 3 fault: evicted Redis keys: spend:key:5095e337ccb797d8a0a48dac9cd2323b7b92e1c754b2d16e96fb529ba27aa62b
- cold repeat 3 fault: Postgres replies delayed 12 s while the next 6 requests ran
- cold repeat 4 fault: evicted Redis keys: spend:key:54e2e8dd5186f9f8cdec0cf043b5ecfce75bb969d77430e687af2b6e96b37a09
- cold repeat 4 fault: Postgres replies delayed 12 s while the next 6 requests ran
- cold repeat 5 fault: before the fault the recorded spend was 0.000000, not 0.120000 (err <nil>)
- cold repeat 5 fault: evicted Redis keys: spend:key:eef6fe5aef4578aa1a30539e2b776463c1474965c13b985480567c88339d8bbd
- cold repeat 5 fault: Postgres replies delayed 12 s while the next 6 requests ran
