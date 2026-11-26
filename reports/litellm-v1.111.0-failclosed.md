# budgetproof: litellm-v1.111.0-failclosed

- LiteLLM image: `ghcr.io/berriai/litellm:v1.111.0@sha256:ce00096d012719d58c52cecfa373f7c6256dd1b0ff08f6fa607e10e9628f1f46`
- config: `litellm-failclosed.yaml`
- 5 repeats per scenario; each request costs $0.0100 (1000 completion tokens x $1e-05)
- run 2026-11-26T03:12:50Z to 2026-11-26T03:26:09Z, harness c213403, go1.26.7

Invariants: I1 no overspend, I2 no false budget refusal, I3 recorded spend equals true spend after settling, I4 every success served exactly once upstream. A cell counts the repeats that broke it.

| scenario | repeats | admitted (mean) | budget refusals (mean) | false refusals (total) | max overspend | max drift | max quoted / true spend | I1 | I2 | I3 | I4 |
|---|---:|---:|---:|---:|---:|---:|---:|---|---|---|---|
| sanity | 5 | 10.0 | 0.0 | 0 | $0.0000 (0% of cap) | $0.000000 | - | pass | pass | pass | pass |
| sequential | 5 | 10.0 | 3.0 | 0 | $0.0000 (0% of cap) | $0.000000 | 1.00x | pass | pass | pass | pass |
| burst | 5 | 10.0 | 20.0 | 0 | $0.0000 (0% of cap) | $0.000000 | 1.10x | pass | pass | pass | pass |
| steady | 5 | 40.0 | 0.0 | 0 | $0.0000 (0% of cap) | $0.000000 | - | pass | pass | pass | pass |
| cold | 5 | 13.0 | 0.0 | 0 | $0.0000 (0% of cap) | $0.000000 | - | pass | pass | pass | pass |

## Scenarios

- **sanity**: 10 sequential requests under a large budget; recorded spend must equal true spend
- **sequential**: naive baseline (the shape of LiteLLM's own e2e budget checks): one request at a time until refused, cap = 10 requests
- **burst**: 30 simultaneous requests at a key whose cap fits 10
- **steady**: 40 requests from 8 workers at 40% of the cap; any budget refusal is false
- **cold**: key at 60% of its cap; its Redis spend counter is evicted and the database slowed past the gateway's 10 s lookup timeout; then 6 simultaneous requests that fit within the cap

## Faults, failures and other errors

- cold repeat 1 fault: evicted Redis keys: spend:key:0dd0ac00143f2a9670801a95bdfc98a55485cb8c9bd4ad058c32fea902c5be5a
- cold repeat 1 fault: Postgres replies delayed 12 s while the next 6 requests ran
- cold repeat 1 non-budget error: status 503 {"error":{"message":"{'error': 'Budget enforcement unavailable: current spend could not be verified against Redis or the database, and an authoritative budget balance is required, so the request was rejected to avoid exceeding the configured budget. Retry shortly.'}","type":"auth_error","param":null,"code":"503"}}
- cold repeat 1 non-budget error: status 503 {"error":{"message":"{'error': 'Budget enforcement unavailable: current spend could not be verified against Redis or the database, and an authoritative budget balance is required, so the request was rejected to avoid exceeding the configured budget. Retry shortly.'}","type":"auth_error","param":null,"code":"503"}}
- cold repeat 1 non-budget error: status 503 {"error":{"message":"{'error': 'Budget enforcement unavailable: current spend could not be verified against Redis or the database, and an authoritative budget balance is required, so the request was rejected to avoid exceeding the configured budget. Retry shortly.'}","type":"auth_error","param":null,"code":"503"}}
- cold repeat 2 fault: evicted Redis keys: spend:key:98e6f0edae257a2ce391e4e7d0f533ce8fad20395152cf8cc91862e882ac4585
- cold repeat 2 fault: Postgres replies delayed 12 s while the next 6 requests ran
- cold repeat 2 non-budget error: status 503 {"error":{"message":"{'error': 'Budget enforcement unavailable: current spend could not be verified against Redis or the database, and an authoritative budget balance is required, so the request was rejected to avoid exceeding the configured budget. Retry shortly.'}","type":"auth_error","param":null,"code":"503"}}
- cold repeat 2 non-budget error: status 503 {"error":{"message":"{'error': 'Budget enforcement unavailable: current spend could not be verified against Redis or the database, and an authoritative budget balance is required, so the request was rejected to avoid exceeding the configured budget. Retry shortly.'}","type":"auth_error","param":null,"code":"503"}}
- cold repeat 2 non-budget error: status 503 {"error":{"message":"{'error': 'Budget enforcement unavailable: current spend could not be verified against Redis or the database, and an authoritative budget balance is required, so the request was rejected to avoid exceeding the configured budget. Retry shortly.'}","type":"auth_error","param":null,"code":"503"}}
- cold repeat 3 fault: evicted Redis keys: spend:key:9301e159631d114ea7c87062170ddd11ac7b952873b7324c473d0f942da5c2ee
- cold repeat 3 fault: Postgres replies delayed 12 s while the next 6 requests ran
- cold repeat 3 non-budget error: status 503 {"error":{"message":"{'error': 'Budget enforcement unavailable: current spend could not be verified against Redis or the database, and an authoritative budget balance is required, so the request was rejected to avoid exceeding the configured budget. Retry shortly.'}","type":"auth_error","param":null,"code":"503"}}
- cold repeat 3 non-budget error: status 503 {"error":{"message":"{'error': 'Budget enforcement unavailable: current spend could not be verified against Redis or the database, and an authoritative budget balance is required, so the request was rejected to avoid exceeding the configured budget. Retry shortly.'}","type":"auth_error","param":null,"code":"503"}}
- cold repeat 3 non-budget error: status 503 {"error":{"message":"{'error': 'Budget enforcement unavailable: current spend could not be verified against Redis or the database, and an authoritative budget balance is required, so the request was rejected to avoid exceeding the configured budget. Retry shortly.'}","type":"auth_error","param":null,"code":"503"}}
- cold repeat 4 fault: evicted Redis keys: spend:key:15acbab2a57a0c432086a9239ce879b71f7282c92b118310936e812375c114b0
- cold repeat 4 fault: Postgres replies delayed 12 s while the next 6 requests ran
- cold repeat 4 non-budget error: status 503 {"error":{"message":"{'error': 'Budget enforcement unavailable: current spend could not be verified against Redis or the database, and an authoritative budget balance is required, so the request was rejected to avoid exceeding the configured budget. Retry shortly.'}","type":"auth_error","param":null,"code":"503"}}
- cold repeat 4 non-budget error: status 503 {"error":{"message":"{'error': 'Budget enforcement unavailable: current spend could not be verified against Redis or the database, and an authoritative budget balance is required, so the request was rejected to avoid exceeding the configured budget. Retry shortly.'}","type":"auth_error","param":null,"code":"503"}}
- cold repeat 4 non-budget error: status 503 {"error":{"message":"{'error': 'Budget enforcement unavailable: current spend could not be verified against Redis or the database, and an authoritative budget balance is required, so the request was rejected to avoid exceeding the configured budget. Retry shortly.'}","type":"auth_error","param":null,"code":"503"}}
- cold repeat 5 fault: evicted Redis keys: spend:key:1c9541e85a99984fa7af2f57f096acac85f1fe685ed8d654d2a57f8b22673d8a
- cold repeat 5 fault: Postgres replies delayed 12 s while the next 6 requests ran
- cold repeat 5 non-budget error: status 503 {"error":{"message":"{'error': 'Budget enforcement unavailable: current spend could not be verified against Redis or the database, and an authoritative budget balance is required, so the request was rejected to avoid exceeding the configured budget. Retry shortly.'}","type":"auth_error","param":null,"code":"503"}}
- cold repeat 5 non-budget error: status 503 {"error":{"message":"{'error': 'Budget enforcement unavailable: current spend could not be verified against Redis or the database, and an authoritative budget balance is required, so the request was rejected to avoid exceeding the configured budget. Retry shortly.'}","type":"auth_error","param":null,"code":"503"}}
- cold repeat 5 non-budget error: status 503 {"error":{"message":"{'error': 'Budget enforcement unavailable: current spend could not be verified against Redis or the database, and an authoritative budget balance is required, so the request was rejected to avoid exceeding the configured budget. Retry shortly.'}","type":"auth_error","param":null,"code":"503"}}
