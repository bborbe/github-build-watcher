# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## Unreleased

- chore: update github.com/bborbe/cqrs to v0.6.22, github.com/bborbe/errors to v1.7.5, github.com/bborbe/http to v1.29.3, github.com/bborbe/kafka to v1.31.1, github.com/bborbe/log to v1.7.13, github.com/bborbe/maintainer to v0.56.2, github.com/bborbe/run to v1.13.3, github.com/bborbe/sentry to v1.11.5, github.com/bborbe/service to v1.12.6, github.com/onsi/ginkgo/v2 to v2.41.1, github.com/onsi/gomega to v1.47.7

## v0.10.0

- feat: label `github_api_rate_limited_total` with the rate-limit class returned by the shared `bborbe/http` classifier (`primary`, `secondary` or `unclassified`) instead of hard-coding `unclassified`, reading and restoring the response body so the caller still reads it

## v0.9.7

- chore: bump github.com/bborbe/agent to v0.159.1 so github.com/bborbe/vault-cli is no longer in go.mod (agent uses github.com/bborbe/vault)

## v0.9.6

- fix: derive the `hack/build-job.yaml` `vendor` init container's Go image from the built ref's `go.mod` `go` directive in `hack/build-cluster.sh` (`golang:<directive>`), so a Go bump no longer leaves the build job behind

## v0.9.5

- chore: update Go to 1.27.5 and github.com/bborbe/agent to v0.151.0, github.com/bborbe/errors to v1.7.2, github.com/bborbe/http to v1.29.0, github.com/bborbe/maintainer to v0.52.3, github.com/bborbe/run to v1.13.1, github.com/bborbe/sentry to v1.11.2, github.com/bborbe/service to v1.12.3, github.com/onsi/ginkgo/v2 to v2.36.0, github.com/onsi/gomega to v1.45.0

## v0.9.4

- chore: update github.com/bborbe/agent to v0.150.0, github.com/bborbe/cqrs to v0.6.19, github.com/bborbe/http to v1.28.3, github.com/bborbe/kafka to v1.30.5, github.com/bborbe/kv to v1.21.32, github.com/bborbe/log to v1.7.11, github.com/bborbe/parse to v1.12.10, github.com/bborbe/time to v1.27.31, github.com/onsi/ginkgo/v2 to v2.35.0

## v0.9.3

- fix: `github_build_watcher_rate_limit_remaining` no longer reports `0` before any core-bucket response has been observed. The gauge is registered at init and therefore exported a zero the moment the process started, so a pod whose startup call was throttled (a header-less 429) raised `RateLimitRemainingCritical` and `RateLimitRemainingLow` against an unmeasured quota. It now publishes `NaN` until the first reading arrives, and a measured `0` is still published as `0`. The reading is also published at the end of the poll instead of before it.

## v0.9.2

- fix: bump github.com/bborbe/maintainer to v0.52.2, which retries a rate-limited GitHub App installation-token refresh instead of failing every request in the poll cycle

## v0.9.1

- chore: update github.com/bborbe/agent to v0.149.0, github.com/bborbe/cqrs to v0.6.18, github.com/bborbe/errors to v1.7.1, github.com/bborbe/http to v1.28.1, github.com/bborbe/kafka to v1.30.4, github.com/bborbe/kv to v1.21.31, github.com/bborbe/log to v1.7.10, github.com/bborbe/maintainer to v0.52.1, github.com/bborbe/parse to v1.12.9, github.com/bborbe/run to v1.13.0, github.com/bborbe/sentry to v1.11.1, github.com/bborbe/service to v1.12.2, github.com/bborbe/time to v1.27.30

## v0.9.0

- fix: a GitHub rate-limit response is now retried with a bounded, header-aware wait (`Retry-After`, then `X-RateLimit-Reset`) instead of failing the request, and a wait longer than five minutes is deferred to the next poll cycle rather than slept. Concurrent GitHub requests are capped at four. The chain is retry → capture → limit → network, so every attempt is still counted and logged. `GITHUB_API_BASE_URL` overrides the API base URL for a stub probe.

## v0.8.2

- chore: remove 23 stale vulnerability ignore IDs
- ci: install Trivy from a pinned, checksum-verified release tarball so the test job stops failing on the removed `apt-key` helper

## v0.8.1

- chore: update Go to 1.27.4 and github.com/bborbe/agent to v0.141.0, github.com/bborbe/cqrs to v0.6.15, github.com/bborbe/errors to v1.6.6, github.com/bborbe/http to v1.26.33, github.com/bborbe/kafka to v1.29.13, github.com/bborbe/kv to v1.21.29, github.com/bborbe/log to v1.7.8, github.com/bborbe/maintainer to v0.51.2, github.com/bborbe/parse to v1.12.7, github.com/bborbe/run to v1.11.11, github.com/bborbe/sentry to v1.10.7, github.com/bborbe/service to v1.11.3, github.com/bborbe/time to v1.27.28, github.com/onsi/ginkgo/v2 to v2.34.0

## v0.8.0

- feat: `make build` resolves `BUILD_TARGET` from a bounded sun probe - sun when reachable, local docker as the fallback. An explicit `BUILD_TARGET` always wins, and the decision prints at parse time so it is visible under `make -n`

## v0.7.1

- chore: restate the do-not-merge contract in the gate workflow

## v0.7.0

- feat: build the image inside a cluster via `make build BUILD_TARGET=<cluster>`

## v0.6.0

- feat: add `github_api_calls_total` and `github_api_rate_limited_total` per-caller counters (labels `service`, `credential`, `bucket`, `outcome`/`class`, `cluster`) with the bucket derived from the request path; new `CLUSTER` env (default `nuke`)

## v0.5.0

- feat: log one `github non-2xx` line per non-2xx GitHub API response at the HTTP boundary (`rateCapturingTransport`), carrying `method`, `host`, `path`, `status`, `resource` (X-RateLimit-Resource), `remaining` (X-RateLimit-Remaining), `retry_after` and a body snippet truncated to 200 runes with `…`; a missing header or empty body is logged as the literal `absent`. Emitted at `glog.V(2)`, which the deployed `-v=2` shows. Without it a 429/403 cannot be split into primary-quota exhaustion and secondary rate limiting — go-github does not log at its HTTP boundary. The full URL and request headers are never logged; the response body is restored for the caller
- chore: bump `golang.org/x/net` to v0.62.0 (GO-2026-6860, GO-2026-6866)

## v0.4.10

- chore: update github.com/bborbe/parse to v1.12.4

## v0.4.9

- chore: update Go to 1.27.3 and github.com/bborbe/agent to v0.112.0, github.com/bborbe/kafka to v1.28.4, github.com/bborbe/maintainer to v0.50.12, github.com/bborbe/sentry to v1.10.5, github.com/bborbe/service to v1.11.0, github.com/bborbe/time to v1.27.17

## v0.4.8

- chore: update github.com/bborbe/agent to v0.101.0, github.com/bborbe/http to v1.26.30

## v0.4.7

- chore: update github.com/bborbe/http to v1.26.29, github.com/bborbe/kafka to v1.27.1, github.com/bborbe/kv to v1.21.18, github.com/bborbe/maintainer to v0.50.11, github.com/bborbe/parse to v1.12.3, github.com/bborbe/service to v1.10.16

## v0.4.6

- chore: update go module dependencies

## v0.4.5

- chore: update Go to 1.27.2 and github.com/bborbe/agent to v0.100.0, github.com/bborbe/cqrs to v0.6.12, github.com/bborbe/errors to v1.6.3, github.com/bborbe/http to v1.26.28, github.com/bborbe/kafka to v1.27.0, github.com/bborbe/kv to v1.21.17, github.com/bborbe/log to v1.7.4, github.com/bborbe/maintainer to v0.50.9, github.com/bborbe/parse to v1.12.2, github.com/bborbe/run to v1.11.2, github.com/bborbe/sentry to v1.10.4, github.com/bborbe/service to v1.10.15, github.com/bborbe/time to v1.27.16, github.com/onsi/ginkgo/v2 to v2.33.1, github.com/onsi/gomega to v1.44.0, github.com/prometheus/client_golang to v1.25.0

## v0.4.4

- fix: bump `osv-scanner` to v2.6.0 and `golang.org/x/net` to v0.60.0 so the Linux vulnerability gates stop failing. v2.3.1 pins `golang.org/x/tools` v0.38.0, whose SSA builder aborts with `unexpected expr: *ast.KeyValueExpr` on the promoted-field composite-literal key Go 1.27 permits in the Linux stdlib, so a repo on the old pin passes locally on darwin and fails only in Linux CI. `x/net` v0.58.0 carries `GO-2026-6603/6610/6611/6612/6617`, which fail both `vulncheck` and `trivy`.

## v0.4.3

- chore: update Go to 1.27.1

## v0.4.2

- fix: `make build` refuses to stamp a version onto a tree that is not that version's tag (`check-version-tag`, escape hatch `ALLOW_UNTAGGED_BUILD=1`). `VERSION` defaults to the newest tag repo-wide, so an operator-run build from an untagged or older tree silently republishes under the newest tag. The guard compares `git describe --exact-match HEAD` against `$(VERSION)` and exits non-zero on mismatch.

## v0.4.1

- chore: update github.com/bborbe/agent to v0.86.0, github.com/bborbe/cqrs to v0.6.10, github.com/bborbe/errors to v1.6.0, github.com/bborbe/http to v1.26.25, github.com/bborbe/kafka to v1.25.11, github.com/bborbe/kv to v1.21.13, github.com/bborbe/maintainer to v0.50.5, github.com/bborbe/parse to v1.11.1, github.com/bborbe/run to v1.10.2, github.com/bborbe/sentry to v1.10.1, github.com/bborbe/service to v1.10.11, github.com/bborbe/time to v1.27.12, github.com/onsi/gomega to v1.43.0

## v0.4.0

- feat: GitHub webhook receiver for instant build-check trigger — `/webhook/github-build` verifies the HMAC signature and dispatches a `TriggerBuildCheckCommand` (scoped to the event's repo) on `workflow_run` events that completed with conclusion=failure on the repository's default branch. Polling stays as backfill. New counters: `webhook_deliveries_total`, `webhook_signature_rejections_total`, `webhook_dispatch_latency_seconds`, `webhook_skipped_total`.

## v0.3.1

- chore: update github.com/bborbe/agent to v0.83.1, github.com/bborbe/errors to v1.5.21, github.com/bborbe/log to v1.6.25, github.com/bborbe/maintainer to v0.50.3

## v0.3.0

- feat: `github_build_watcher_rate_limit_remaining` gauge — exposes the shared GitHub App installation token's core-bucket remaining (captured at the transport layer, scoped to `X-RateLimit-Resource: core`), closing the monitoring blind spot for this shared-token consumer (pr/release watchers already exposed theirs)

## v0.2.2

- chore: update go module dependencies

## v0.2.1

- chore: update Go to 1.27.0 and dependencies (github.com/bborbe/{argument/v2,cqrs,errors,http,k8s,kafka,kv,log,maintainer,math,parse,run,sentry,service,strimzi,time,validation,vault-cli}, github.com/IBM/sarama to v1.60.2, github.com/go-openapi/swag to v0.29.1, k8s.io/{api,apiextensions-apiserver,apimachinery,client-go} to v0.36.4)

## v0.2.0

- feat: publish `CompleteCommand` on red→green transition — closes the open build-failure vault task as completed (episode-derived task_id + recovery SHA) when the build recovers (spec 076)

## v0.1.7

- fix: emit `stage` field in build-fix task frontmatter — the executor's stage gate requires `stage == branch` (dev/prod), and without it the build-fix agent silently skips every emitted build-failure task (second emission bug after phase `todo`; fixes the build-fix pipeline e2e on dev)

## v0.1.6

- chore: Bump errcheck to v1.20.0 and golangci-lint to v2.13.1 for Go 1.27 support
## v0.1.5

- Update Go to 1.26.6 and update dependencies

## v0.1.4

- chore: Update Go to 1.26.6 and update dependencies
- fix: Fix GO-2026-6179, GO-2026-6180, CVE-2026-56864, CVE-2026-56865 (golang.org/x/mod transparency log tile verification bypass and hash verification issues)
- fix: Fix GO-2026-5026, GO-2026-5972, GO-2026-6089, GO-2026-6090, GO-2026-6218 (stdlib vulnerabilities via Go directive bump)
## v0.1.3

- Update Go to 1.26.6 and update dependencies (golang.org/x/mod to v0.40.0 addressing GO-2026-6179, GO-2026-6180, CVE-2026-56864, CVE-2026-56865; stdlib CVEs addressed via Go 1.26.6)

## v0.1.2

- Update Go dependencies (agent, cqrs, errors, http, kafka, kv, log, maintainer, parse, run, sentry, service, time)
- Bump Docker base images to golang:1.26.5 and alpine:3.24
- Add vulncheck ignore for GO-2026-5932 (no-fix advisory)
- Fix README links and paths for standalone repo layout

## v0.1.1

- refactor: import the shared library from its new root module path `github.com/bborbe/maintainer` (was `github.com/bborbe/maintainer/lib`) and bump to `@v0.45.0`. The maintainer repo flattened `lib/` to its root to match the `bborbe/agent` layout. No behavior change.

## v0.1.0

- Extracted from the `bborbe/maintainer` monorepo (`watcher/github-build`) into a standalone
  publish-only repository. Shared code now comes from the versioned
  `github.com/bborbe/maintainer/lib` module instead of a local `replace`. Builds and
  publishes `docker.io/bborbe/github-build-watcher:<version>` via `make buca`.
