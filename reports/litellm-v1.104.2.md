# budgetproof: litellm-v1.104.2

- LiteLLM image: `ghcr.io/berriai/litellm:v1.104.2@sha256:3d88bd757134a00e8c00237b85a021ab1f6d54abb9c1df750f411dbe7256a500`
- config: `litellm.yaml`
- 5 repeats per scenario; each request costs $0.0100 (1000 completion tokens x $1e-05)
- run 2026-11-26T01:26:42Z to 2026-11-26T01:38:15Z, harness e1afd0c, go1.26.7

Invariants: I1 no overspend, I2 no false budget refusal, I3 recorded spend equals true spend after settling, I4 every success served exactly once upstream. A cell counts the repeats that broke it.

| scenario | repeats | admitted (mean) | budget refusals (mean) | false refusals (total) | max overspend | max drift | max quoted / true spend | I1 | I2 | I3 | I4 |
|---|---:|---:|---:|---:|---:|---:|---:|---|---|---|---|
| sanity | 5 | 10.0 | 0.0 | 0 | $0.0000 (0% of cap) | $0.000000 | - | pass | pass | pass | pass |
| sequential | 5 | 10.0 | 3.0 | 0 | $0.0000 (0% of cap) | $0.000000 | 1.00x | pass | pass | pass | pass |
| burst | 5 | 10.0 | 20.0 | 0 | $0.0000 (0% of cap) | $0.000000 | 1.50x | pass | pass | pass | pass |
| steady | 5 | 40.0 | 0.0 | 0 | $0.0000 (0% of cap) | $0.000000 | - | pass | pass | pass | pass |
| cold | 5 | 19.0 | 0.0 | 0 | $0.0000 (0% of cap) | $0.040000 | - | pass | pass | **FAIL 3** | pass |

## Scenarios

- **sanity**: 10 sequential requests under a large budget; recorded spend must equal true spend
- **sequential**: naive baseline (the shape of LiteLLM's own e2e budget checks): one request at a time until refused, cap = 10 requests
- **burst**: 30 simultaneous requests at a key whose cap fits 10
- **steady**: 40 requests from 8 workers at 40% of the cap; any budget refusal is false
- **cold**: key at 60% of its cap; its Redis spend counter is evicted and the database slowed past the gateway's 10 s lookup timeout; then 6 simultaneous requests that fit within the cap

## Violations

- cold: I3 drift: recorded spend $0.150000 vs true $0.190000 (x2)
- cold: I3 drift: recorded spend $0.160000 vs true $0.190000 (x1)

## Faults, failures and other errors

- cold repeat 1 fault: evicted Redis keys: spend:key:e1922ae7798f30655be776d39ebbe376a101492f398e9ac2b0ada7f325b9faee
- cold repeat 1 fault: Postgres replies delayed 12 s while the next 6 requests ran
- cold repeat 2 fault: evicted Redis keys: spend:key:bfbb5233db6496a617b64f51d19785bb450c468c23d00af5f67424547d27063d
- cold repeat 2 fault: Postgres replies delayed 12 s while the next 6 requests ran
- cold repeat 3 fault: evicted Redis keys: spend:key:ed85abca715e1ece5f87a92de7cea6db0c39744b24d04d75014782f3b3d8bd88
- cold repeat 3 fault: Postgres replies delayed 12 s while the next 6 requests ran
- cold repeat 4 fault: evicted Redis keys: spend:key:cee572e652df868f03c5850e1f264b76d8b3fa65c2529b65d4ab98cbaae19807
- cold repeat 4 fault: Postgres replies delayed 12 s while the next 6 requests ran
- cold repeat 5 fault: evicted Redis keys: spend:key:c244ab01824e89588e444a86e137bf5bd0a4af07e9e797f8b07b1f088a5bba1e
- cold repeat 5 fault: Postgres replies delayed 12 s while the next 6 requests ran
