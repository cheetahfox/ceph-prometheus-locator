# ceph-prometheus-locator

Small HTTP service (Go, [gofiber](https://gofiber.io)) that finds which Ceph manager node
is currently serving the Ceph-managed Prometheus endpoints, and republishes them behind a
single, stable address. External Prometheus/Thanos scrape configs point at this service,
so the Ceph cluster can move its manager without breaking monitoring.

Personal infrastructure tool by the repo owner; not a general-purpose library. It solves
one operator's problem and values boring, reviewable code over generality.

## What it does

- Polls every URL in the config file on an interval; a node that answers `200` is the
  active manager.
- `/sd/prometheus/sd-config` proxies the active node's service-discovery response, which
  is the whole reason the service exists.
- `/api/v1/status` reports the active node's host+path as JSON; `/api/v1/dashboard` and
  `/dashboard` do the same for the Ceph dashboard (JSON body vs `302` redirect).
- `/healthz`, `/readyz`, `/metrics` for container orchestration and scraping.

## Layout

| Package | Responsibility |
| ------- | -------------- |
| `main.go` | Load config, register routes, listen on `:8080`, shut down on SIGINT/SIGTERM |
| `config` | Environment variables plus the host list config file; read once via `config.Load()` from `main`, no work at import time |
| `cephlocator` | Host table, background health polling, "which node is active" queries |
| `api/v1` | HTTP handlers, service-discovery proxying, `HOST_DOMAIN` rewriting, dashboard URLs |
| `router` | Route registration only |
| `health` | Readiness flag and the health/readiness handlers |

## Conventions

- `gofmt` clean; `go vet ./...` clean. Standard library first: dependencies are pulled in
  by dependabot and adding one needs an explicit reason.
- Configuration is package-level state in `config`, read through `config.Load()` called
  from `main`. Do not reintroduce an `init()` that reads the environment or the config
  file: it runs before tests and panics before any test can run.
- Handlers keep the existing shape: resolve state, answer JSON errors with the same status
  codes already in use, and increment `api_requests_total` with the registered path as the
  `endpoint` label.
- Tests are plain `go test`, table-driven where there is more than one case. Save and
  restore package state (`cephlocator.Hosts`, `config.*`) around each test rather than
  relying on ordering. Tests must not require `config.json` or a live Ceph cluster; use
  `httptest` servers.
- Behaviour, endpoints and environment variables are documented in `README.md`. Keep the
  env var table there current; it is the only user-facing reference.

## Trust model

The service has no authentication and is meant to sit on a trusted network. The config
file and environment are trusted operator input; HTTP request input is not.

Outbound requests must only ever go to hosts from the config file. Never build an upstream
target from a caller-supplied host, header, or redirect: the proxy exists on a network
that can reach the Ceph cluster, so a caller-controlled target would be an SSRF primitive.
The `Location` header of the dashboard redirect is built from config-derived state for the
same reason.

## Working here

```bash
go build ./... && go test ./...
DEBUG=true REFRESH_INTERVAL=1 LOCATOR_CONFIG=./config.json go run .
```

Work happens on topic branches (`git checkout -b <topic>`) with a pull request per change;
`main` is protected by review. There is no plan file; the roadmap is the GitHub issue
tracker. The release workflow (`.github/workflows/push.yml`) only builds and publishes a
container image for tags, so nothing gates on tests today - run them locally.
