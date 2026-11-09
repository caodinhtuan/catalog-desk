# Vận hành — Prometheus và Redis

Chạy lệnh từ project root. Setup/start/restart: [Project README](../../README.md).
Rollout/rollback/restore gates: [Deployment](../deployment/ci_cd.md).

- [Prometheus metrics](#prometheus-metrics)
- [Business cache và outbox](#business-cache)

## Prometheus metrics

The application exposes a Prometheus-compatible `/metrics` endpoint protected by dedicated HTTP Basic Auth.
Configure both `METRICS_USERNAME` and `METRICS_PASSWORD` in `.env`, then restart the application.
Without credentials configured, `/metrics` returns `503`; missing or incorrect client credentials return `401`.
Browser login sessions do not grant access to metrics.

### Available metrics

| Metric                                       | Type      | Labels                     | Description                                                                                 |
|----------------------------------------------|-----------|----------------------------|---------------------------------------------------------------------------------------------|
| `catalog_desk_http_requests_total`           | Counter   | `method`, `path`, `status` | Total HTTP requests handled, broken down by method, matched route pattern, and status code. |
| `catalog_desk_http_request_duration_seconds` | Histogram | `method`, `path`           | End-to-end request duration in seconds, measured across the full middleware stack.          |
| `catalog_desk_http_requests_in_flight`       | Gauge     | —                          | Number of requests currently being processed.                                               |
| `catalog_desk_http_response_size_bytes`      | Histogram | `method`, `path`           | Response body size in bytes.                                                                |

The `path` label uses the registered ServeMux route pattern (e.g. `GET /products/{id}`), resolved before middleware
copies the request. Unknown routes use `unmatched`; raw URLs and query strings never become path labels.

### Verify the endpoint

With the server running, fetch metrics directly:

```sh
curl --user prometheus http://127.0.0.1:4040/metrics
```

Enter the `METRICS_PASSWORD` when curl prompts. A healthy response includes `catalog_desk_*` application
metrics.
Use the username and port configured by `METRICS_USERNAME` and `HTTP_ADDR` in `.env`.

### Scrape with Prometheus

A scrape configuration is provided at [`prometheus.yml`](../../prometheus.yml), currently targeting
`127.0.0.1:4040` every 10 seconds. Keep its target in sync with `HTTP_ADDR` in `.env` and start the application first.
Its `basic_auth.username` must match `METRICS_USERNAME` (local example: `prometheus`).
Create `.env.prometheus` next to `prometheus.yml` containing only the same password as `METRICS_PASSWORD`.
This file is ignored by Git; keep it private with `chmod 600 .env.prometheus`.
For example, set `METRICS_USERNAME=prometheus` and
`METRICS_PASSWORD='your-private-password'` in `.env`.

Validate the configuration and start Prometheus from the project root in a separate terminal:

```sh
promtool check config prometheus.yml
prometheus \
  --config.file=prometheus.yml \
  --storage.tsdb.path=tmp/prometheus/data \
  --web.listen-address=127.0.0.1:9090
```

Open <http://127.0.0.1:9090> and query `up{job="catalog-desk"}`. After the first scrape it should return `1`.
Query `catalog_desk_http_requests_total` to see application request counts, or inspect
<http://127.0.0.1:9090/targets> for target health.

Press `Ctrl+C` in the Prometheus terminal to stop it. Metrics data stays in `tmp/prometheus/data` across restarts.
This local setup does not start automatically when the machine boots.

> **Security note:** Use HTTPS when scraping across a network: Basic Auth does not encrypt credentials.
> For local tests, the app and Prometheus listen on loopback. In production, restrict `/metrics` at the reverse proxy
> to your Prometheus server as well.


<a id="business-cache"></a>

## Business cache và outbox operations

### Business read cache and outbox observation

Optional Redis cache covers workspace settings. Forms/filters now use bounded database lookups;
legacy full-options APIs/keys remain invalidated for older binaries during rollout. Permission gates run
on every lookup search/hydration request. Session checks and transactional price/stock decisions continue to use
PostgreSQL. See [Plan 08 and local evidence](../plans/database_cache/plan-08-database-cache.md).

1. Keep `DB_CACHE_ENABLED=false` and run `make migrate` to apply migration 0008.
2. Configure a private `REDIS_URL` and a `DB_CACHE_KEY_PREFIX` unique to this environment/database (for example
   `catalog-desk:local:catalog-dev:db`). All instances serving that DB must share it.
3. Set `DB_CACHE_ENABLED=true`, then restart with `make run`. The worker drains pending invalidation
   events before permitting cache hits. Redis outage falls back to bounded DB loads.

Defaults and limits are in [.env.example](../../.env.example). Workspace TTL is 5 minutes; legacy options TTL is
1 minute. Saves/deletes invalidate after commit. DB triggers enqueue durable retry events, including
for direct SQL and cascades; the worker retries with backoff. This is eventual consistency: a brief
commit/delete window and already-running reads can return old data. TTL bounds stale cache entries.

The dedicated business Redis pool can use up to `REDIS_POOL_SIZE` connections in addition to the
existing authorization and rate-limit pools. Size aggregate Redis/DB capacity for all instances.
Observe these metrics through the existing authenticated `/metrics` endpoint:

-

`catalog_desk_db_cache_operations_total{operation="hit|miss|load|error|rejected|invalidation|invalidation_error|shared"}`
- `catalog_desk_db_cache_ready` (1 after startup/recovery backlog is drained)
- `catalog_desk_db_cache_outbox_pending` and `catalog_desk_db_cache_outbox_oldest_seconds`

Outbox gauges reflect the last successful database observation; they are shared DB state, so do not
sum them across instances. Alert on increasing backlog/age, readiness stuck at 0 and DB load rejections.
A DB-only observer runs even when the cache/Redis worker is disabled. It polls at
`DB_CACHE_OUTBOX_OBSERVATION_INTERVAL=15s` with `DB_CACHE_OUTBOX_OBSERVATION_TIMEOUT=1s`.
Scraping metrics reads in-memory observations and does not query PostgreSQL. Also check
`catalog_desk_db_cache_outbox_observation_success`,
`catalog_desk_db_cache_outbox_last_success_timestamp_seconds` and
`catalog_desk_db_cache_outbox_observation_errors_total` before trusting a pending=0 value.
A failed observation retains the previous gauges. Readiness uses a separate EXISTS check after each
bounded batch and may recover before the next metrics observation.
Inspect pending events manually when needed:

```sql
SELECT count(*), min(created_at)
FROM cache_invalidation_outbox;
```

Rollback: set `DB_CACHE_ENABLED=false` and restart. Triggers still enqueue events; monitor backlog
while disabled. Before re-enabling, rotate `DB_CACHE_KEY_PREFIX` and allow the worker to drain. Also
rotate the prefix after DB restore or schema reset. Keep the migration and pending events; do not
flush shared Redis or delete pending outbox rows. See
the [Plan 09F runbook and measurements](../performance/plan-09/README.md#09f).

For local integration and benchmark, use a disposable `TEST_DATABASE_URL` and installed `redis-server`:

```sh
go test -race ./test/cache ./test/config
make benchmark-db-cache
```

Tests start their own ephemeral Redis process. The benchmark measures actual repository SQL through
pgx tracing and writes `/tmp/catalog-db-cache-benchmark.json`; it excludes HTTP/session queries.
Reduced SQL count does not guarantee lower latency: Redis round trips and JSON processing can be
slower than local PostgreSQL for small datasets. Staging/production load and outage checks remain required.
