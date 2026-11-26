# budgetproof: litellm-v1.111.0-sanity

- LiteLLM image: `ghcr.io/berriai/litellm:v1.111.0@sha256:ce00096d012719d58c52cecfa373f7c6256dd1b0ff08f6fa607e10e9628f1f46`
- config: `litellm.yaml`
- 1 repeats per scenario; each request costs $0.0100 (1000 completion tokens x $1e-05)
- run 2026-11-26T01:03:13Z to 2026-11-26T01:03:39Z, harness 2077908, go1.26.7

Invariants: I1 no overspend, I2 no false budget refusal, I3 recorded spend equals true spend after settling, I4 every success served exactly once upstream. A cell counts the repeats that broke it.

| scenario | repeats | admitted (mean) | budget refusals (mean) | false refusals (total) | max overspend | max drift | max quoted / true spend | I1 | I2 | I3 | I4 |
|---|---:|---:|---:|---:|---:|---:|---:|---|---|---|---|
| sanity | 1 | 10.0 | 0.0 | 0 | $0.0000 (0% of cap) | $0.000000 | - | pass | pass | pass | pass |

## Scenarios

- **sanity**: 10 sequential requests under a large budget; recorded spend must equal true spend
