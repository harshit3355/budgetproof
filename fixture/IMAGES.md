# Images, pinned by digest

Resolved from the registries on 2026-11-26. `scripts/run.sh` refuses any 1.107.0 image: that release was compromised with a credential stealer (BerriAI/litellm#47826), and its tags were pulled.

| image | tag | digest | why it is here |
|---|---|---|---|
| ghcr.io/berriai/litellm | v1.111.0 (= `main-stable` on 2026-11-26) | `sha256:ce00096d012719d58c52cecfa373f7c6256dd1b0ff08f6fa607e10e9628f1f46` | the current stable release |
| ghcr.io/berriai/litellm | v1.104.2 | `sha256:3d88bd757134a00e8c00237b85a021ab1f6d54abb9c1df750f411dbe7256a500` | a reporter on #36926 reproduced the 2x spend-counter bug on this version (2026-10-09) |
| ghcr.io/berriai/litellm | main-v1.82.3-stable | `sha256:b959a1816fa454a14d2842242d0fa1cd0d39f96fc94d3a1f4e1de4e48e2398c6` | #26672 (budget enforcement bypassed) was filed against v1.82.3; it predates budget reservation |
| postgres | 16 | `sha256:07abc3f43c9395b0bdbbab36bc25ddb0e8d83cd4fcafb5fb7d6abe14ff156dd8` | LiteLLM's own compose uses postgres:16 |
| redis | 7.4-alpine | `sha256:7f7d30b7fdd09467bac58198a1f166dd69789d348d4fe859cccb20e0cf287fbe` | the cross-replica spend counter |
| ghcr.io/shopify/toxiproxy | 2.12.0 | `sha256:9378ed52a28bc50edc1350f936f518f31fa95f0d15917d6eb40b8e376d1a214e` | database latency for the `cold` scenario |

Pass images as `ghcr.io/berriai/litellm:v1.111.0@sha256:ce00...`: the tag documents the version and the digest fixes the bytes.
