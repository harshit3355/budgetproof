# budgetproof

**LiteLLM lets you give every team or virtual key a `max_budget`. Since April 2026, six different people have reported that the cap does not hold. Either requests keep succeeding after spend passes it, or they are refused with `budget_exceeded` while real spend is far below it. budgetproof replays those situations against the exact LiteLLM image and config you run, and measures overspend, false refusals and spend drift against what the provider actually served.**

It is a test harness, not a proxy. It sends traffic only to a local fake provider, so a run costs nothing and can't touch a real account.

Write-up on Medium: [30 Requests, a Cap of 10: Do LiteLLM Budgets Hold Under Load?](https://medium.com/@harshitnagila555/30-requests-a-cap-of-10-do-litellm-budgets-hold-under-load-65bc7484adc8)

## The problem

A shared LLM gateway in front of Azure OpenAI, Bedrock or OpenAI is how many platform teams give out model access: one virtual key per team, each with a spend cap. LiteLLM enforces the cap in two ways:
- a pre-call **reservation**, which estimates the request's maximum cost and refuses it if that would cross the cap;
- a **spend counter**, kept in Redis across replicas and reconciled with Postgres in the background.

Both are hard to get right under concurrency, restarts and slow databases. LiteLLM's documentation describes the trade-offs, but only in words. Disabling reservation "can allow concurrent requests to exceed a configured budget" ([Budget reservation](https://docs.litellm.ai/docs/proxy/budget_reservation)). When Redis restarts from an older snapshot, the shared spend counter "can read lower than what was really spent", and by default LiteLLM still admits the request, which "can let a budget run over" ([Fail-closed budget enforcement](https://docs.litellm.ai/docs/proxy/fail_closed_budgets)).

LiteLLM's own end-to-end tests (`tests/e2e/coverage_registry/quota_management.yaml`, checked 2026-11-26) contain 26 budget checks. All of them are single-request checks of the form "blocks over limit" or "resets after window". None covers:
- a concurrent burst at the cap;
- a false refusal under the cap;
- a cold or evicted counter;
- a slow database.

Every bug report below is one of those.

## Who hits it

| issue | reporter | opened | what they saw |
|---|---|---|---|
| [BerriAI/litellm#26672](https://github.com/BerriAI/litellm/issues/26672) | lin0703 | 2026-04-28 | spend kept increasing and requests kept succeeding past `max_budget` (v1.82.3) |
| [#27639](https://github.com/BerriAI/litellm/issues/27639) | nkhanpa-art | 2026-05-11 | random `BudgetExceededError` while database spend was near $0 |
| [#28283](https://github.com/BerriAI/litellm/issues/28283) | psarma89 | 2026-05-19 | Redis spend counter at 3–6x the real spend in Postgres |
| [#36926](https://github.com/BerriAI/litellm/issues/36926) | gianito, with ravinder79 and bolivia | 2026-08-14 | `429 budget_exceeded` near the end of batch runs, quoting a spend of `max_budget` + recent spend; others reproduced an exact 2x variant, still present in v1.104.2 |
| [#52362](https://github.com/BerriAI/litellm/issues/52362) | nobbs | 2026-11-17 | the pre-call reservation is never released when a streamed request is abandoned |
| [#53018](https://github.com/BerriAI/litellm/issues/53018) | Bytechoreographer | 2026-11-20 | a cold key counter doubles to 2x spend when the database reseed times out under concurrency, so the key is refused below its cap (fix [#52806](https://github.com/BerriAI/litellm/pull/52806) merged 2026-11-24) |

Individual bugs get fixed quickly, but the class keeps coming back: these reports span v1.82 to v1.108. A harness that you run against your own pinned image and config before upgrading catches the next one.

## What it does

`budgetproof run` creates a fresh virtual key for each scenario, sends traffic, then checks four invariants against the fake provider's ledger:

| invariant | meaning |
|---|---|
| **I1 no overspend** | what the provider served for the key ≤ the key's `max_budget` |
| **I2 no false refusal** | no `budget_exceeded` while the cap still had room for the refused request |
| **I3 no drift** | the spend LiteLLM records (`/key/info`) equals what was served, once it settles |
| **I4 exactly once** | every success LiteLLM returned was served once by the provider |

The ground truth is exact by construction:
- The fake provider reports the completion tokens the harness asked for.
- Only output tokens are priced in the fixture config.
- Every request sets `max_tokens` to its completion.

So each request costs exactly `tokens × price`, and LiteLLM's own pre-call estimate equals it. A correct gateway can meet all four invariants at once, so any violation is a gateway problem, not a measurement artefact.

| scenario | traffic | what it catches |
|---|---|---|
| `sanity` | 10 sequential requests, huge cap | the measurement itself: recorded spend must equal served spend |
| `sequential` | one request at a time until refused, cap = 10 requests | the naive check, the shape of LiteLLM's own e2e tests (baseline) |
| `burst` | 30 simultaneous requests, cap = 10 | overspend from a race between concurrent admissions |
| `steady` | 40 requests from 8 workers at 40% of the cap | false refusals under normal load |
| `cold` | key at 60% of its cap; its Redis counter evicted and Postgres slowed past the 10 s lookup timeout; then 6 simultaneous requests that fit | the #53018 / #36926 doubled counter |

Each scenario runs 5 times by default, because concurrency isn't deterministic. The report gives counts and worst cases.

## Architecture

```
               internal Docker network "lab" (no internet)
 ┌───────────┐  chat + admin   ┌─────────┐   OpenAI API   ┌───────────────┐
 │ harness   │ ──────────────▶ │ LiteLLM │ ─────────────▶ │ fake provider │
 │budgetproof│                 │ (pinned │                │ (ledger =     │
 └───────────┘                 │ digest) │                │ ground truth) │
   │   │  ▲ GET /ledger        └─────────┘                └───────────────┘
   │   │  └───────────────────────────────────────────────────────┘
   │   │ SCAN/DEL spend keys        │ Redis      │ Postgres via Toxiproxy
   │   └──────────────────────▶ ┌───────┐   ┌───────────┐   ┌──────────┐
   │                            │ redis │   │ toxiproxy │──▶│ postgres │
   └── add/clear latency ─────────────────▶ └───────────┘   └──────────┘
```

- `cmd/fakeupstream`: an OpenAI-compatible chat endpoint that streams or not, honours `max_tokens`, and records every request in `/ledger`.
- `cmd/budgetproof`: the scenario runner. It writes `reports/<label>.json` (every repeat, machine-readable) and `reports/<label>.md` (the matrix).
- `fixture/`: Docker Compose, the LiteLLM configs (default, `litellm-noreserve.yaml`, `litellm-failclosed.yaml`) and image digests (`IMAGES.md`).

## Measured results (2026-11-26)

**On LiteLLM v1.111.0 with the default config, all four invariants held in 25 of 25 repeats.** That includes a 30-request burst at a 10-request cap and a key whose Redis counter was evicted during a 12-second database stall. Two other cases failed:
- **Reservation off.** With budget reservation turned off (`disable_budget_reservation: true`), the same burst spent **3x the cap in 5 of 5 repeats**.
- **v1.104.2.** It lost part of a key's recorded spend after the database stall.

Each request costs $0.01, and each cell covers 5 repeats:

| image | config | sanity | sequential | burst | steady | cold |
|---|---|---|---|---|---|---|
| v1.111.0 | default | pass | pass | pass | pass | pass |
| v1.104.2 | default | pass | pass | pass | pass | **I3 in 1 of 5**: $0.02 of $0.19 still unrecorded 90 s later |
| v1.111.0 | `litellm-noreserve.yaml` | pass | **I1 in 5 of 5**: 11 requests served at a 10-request cap (+10%) | **I1 in 5 of 5**: all 30 served at a 10-request cap (+200%) | pass | pass |
| v1.111.0 | `litellm-failclosed.yaml` | pass | pass | pass | pass | pass; the 6 requests during the stall got `503 Budget enforcement unavailable` |

Reports: [`v1.111.0`](reports/litellm-v1.111.0.md), [`v1.104.2`](reports/litellm-v1.104.2.md), [`noreserve`](reports/litellm-v1.111.0-noreserve.md) and [`failclosed`](reports/litellm-v1.111.0-failclosed.md). Each one names the harness commit it ran at. The JSON next to each report has every repeat.

What the cells mean:
- **Reservation is what holds the cap under concurrency.** Without it, LiteLLM checks only the spend already recorded, so 30 simultaneous requests all pass the check before any of them is charged. Even one-at-a-time traffic gets one request past the cap. LiteLLM's docs warn about this ("can allow concurrent requests to exceed a configured budget"); this measures it. A single-request test like LiteLLM's own e2e checks only shows the +10%, not the +200%.
- **v1.104.2 can lose spend when the database stalls.**
  - While Postgres was slowed, its spend-update transaction failed with Prisma `P2028` ("Unable to start a transaction in the given time"), the same error reported in [#11334](https://github.com/BerriAI/litellm/issues/11334).
  - In 1 of 5 repeats, the key's recorded spend stayed $0.02 (10.5%) below what was served.
  - A key with under-recorded spend can later be served that much past its cap. That consequence wasn't measured here.
  - v1.111.0 recorded every cent in 10 of 10 stalled repeats, with and without fail-closed.
- **Fail-closed trades availability for certainty.** With `fail_closed_budget_enforcement: true`, the requests that arrived while spend couldn't be read were rejected. They got HTTP 503 with a message saying spend "could not be verified", not a budget-exceeded error, and they weren't charged. The default (fail-open) served them and still charged correctly.
- **Not reproduced: the doubled counter of [#53018](https://github.com/BerriAI/litellm/issues/53018) / [#36926](https://github.com/BerriAI/litellm/issues/36926).** No false refusal appeared in 20 cold repeats across both versions.
  - On v1.104.2, the requests that were refused during a burst quoted spend up to 1.6x the true spend, against 1.1x on v1.111.0. Those refusals were still correct.
  - This fixture may not reach #53018's exact trigger: here the database reseed fails with an error rather than timing out silently.

### How the harness was checked

- **Positive control.** The reservation-off config overspends by construction, and the harness flagged it in 10 of 10 repeats. A harness that only ever says "pass" would miss that.
- **Bugs found in the harness itself.** The first real runs exposed three. The first and third have unit tests. The reports from before each fix are kept under `reports/*-harness-<commit>.md`.
  1. **Lost responses counted as violations.** Requests that hit the client timeout during the stall, and were still served, were counted as exactly-once violations. Fixed in e1afd0c.
  2. **Late writes counted as drift.** Without reservation, recorded spend can sit unchanged for over 25 s before a batch write lands. An early "stopped changing" exit turned those late writes into drift. The harness now waits the full 90 s. Fixed in c9790d2.
  3. **The fail-closed 503 counted as a budget refusal.** Its message contains "budget" and "exceeding". Fixed in c213403.

## Quick start

The code is public for reading; for permission to use it, open an issue.

Needs Docker with Compose v2, Go 1.26 (to build two static binaries), bash, and about 3 GB of disk per LiteLLM image.

```bash
git clone https://github.com/harshit3355/budgetproof && cd budgetproof
go test ./...
scripts/run.sh litellm-v1.111.0 \
  ghcr.io/berriai/litellm:v1.111.0@sha256:ce00096d012719d58c52cecfa373f7c6256dd1b0ff08f6fa607e10e9628f1f46
cat reports/litellm-v1.111.0.md
```

`scripts/run.sh <label> <image@digest> [config] [scenarios] [repeats]` brings the fixture up, runs the harness, saves LiteLLM's log next to the report and tears everything down. It exits 0 when every invariant held, 1 when one broke, and anything else when the run itself failed.

To check your own setup, put your LiteLLM config's budget-related `general_settings` into `fixture/litellm.yaml`, keeping the `bp-model` entry that points at the fake provider, and pass your image digest.

## Failure and security model

- **The gateway under test can't reach the internet.** Every container sits on an internal Docker network, and the only "provider" is the local fake. This matters because a LiteLLM release was compromised with a credential stealer ([#47826](https://github.com/BerriAI/litellm/issues/47826), 1.107.0). `scripts/run.sh` refuses that version.
- Images are pinned by digest (`fixture/IMAGES.md`).
- The LiteLLM container runs read-only, with all capabilities dropped and `no-new-privileges`, as in LiteLLM's own compose file.
- Every key and password in the fixture is a throwaway value. Postgres runs on tmpfs, so nothing persists between runs.
- The harness never retries. A transport error or a non-budget error is reported as "other error", with a sample in the report, and is not counted as a budget result.
- A run that can't set up a scenario (for example, no Redis configured for `cold`) marks it "could not run" instead of passing it.

## Limits

- **One replica.** Several replicas sharing Redis, a Redis restart and abandoned streams (#52362) are planned scenarios, not yet built.
- **Exact estimates by design.** Real clients often omit `max_tokens` and real prompts are priced, so LiteLLM's reservation is only an estimate. Real-world overspend and false refusals can be larger than what this fixture shows.
- **The fake bills what it delivered.** A real provider may bill tokens generated after a client disconnects. For disconnects, the ledger is a lower bound.
- **Faults are simplified.** Counter eviction is a Redis `DEL`, and the slow database is a fixed Toxiproxy latency. That is the trigger #53018 describes ("key lookup did not answer within 10s"), not a model of every outage.
- **Small scale.** The fixture runs on a single machine, with 5 repeats per scenario. A pass means "no violation found at this scale", not "proven correct". The v1.104.2 spend loss showed in 1 of 5 repeats in the final run. An earlier run, with the early settle exit, flagged 3 of 5, but those can't be told apart from late writes, so they aren't counted.
- **A stall is slow, not down.** Toxiproxy delays Postgres replies by 12 s; it never drops the connection. Under that delay, 3 requests in one repeat of the first v1.111.0 run took more than the harness's 2-minute client timeout.
- **Version-specific.** Results hold for the tested image digests and config only. LiteLLM ships several releases a day.
- **Chat completions only.** No `/v1/messages`, passthrough routes (#36926 used them), batches or per-team, per-user and per-tag budgets yet.

## Lineage and prior art

- LiteLLM's own unit tests for budget reservation, and its e2e coverage registry. budgetproof covers the concurrency and fault cells that registry lacks, and could later be proposed upstream as registry entries.
- Ground-truth invariant checking of distributed systems under faults, in the style of Jepsen: an external observer's ledger, not the system's own counters.
- The same idea as my synthetic `chaos-witness` prototype (contract-driven fault tests), applied here to a real gateway.
- Other gateways with budgets or quotas, such as Agent Router (formerly Envoy AI Gateway) QuotaPolicy, could become further targets for the same invariants.

## Maintenance

- Image digests are updated by hand in `fixture/IMAGES.md`.
- CI runs the unit tests on every push. Full fixture runs happen locally or on demand, to keep Actions minutes low.
- All rights reserved; see [LICENSE](LICENSE).
