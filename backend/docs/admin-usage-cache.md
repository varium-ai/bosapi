# Administrative usage display snapshots

The administrative organization dashboard and `usage/total`, `usage/daily`,
`usage/weekly`, and `usage/monthly` endpoints use versioned display snapshots.
This cache is separate from accounting, quotas, balances, and gateway authorization.

## Data source and consistency

Whole UTC business days read `usage_daily_rollups` only. The display path does
not add pending ledger rows to totals. Name lookups use organization and Key
metadata; historical organization attribution comes from the matching rollup
buckets. IP and partial-day filters retain the ledger fallback with the same
three-second background-task deadline.

A repeatable-read, read-only transaction reads counters and probes pending work.
Each physical pending index probe reads at most 1,001 records. A saturated probe
makes freshness unknown and withholds the result. Otherwise the validity deadline
is no later than the oldest observed pending event plus 30 minutes, capped at
30 minutes from load start. The probe is global and conservative: backlog outside
the requested range can also make a display snapshot unavailable.

One organization dashboard snapshot contains its summary, rankings, and up to
10,000 organization/day rows. Pages are sliced from this value and share its
`snapshot_id`. Sending an obsolete `snapshot_id` returns `replaced`; the frontend
returns to the first page. Separate total/day/week/month endpoints have their own
snapshots and do not claim cross-endpoint transactional consistency.

## Storage and refresh

Redis shares successful snapshots across processes and restarts. Each process
also holds bounded local copies. Redis retains values for 24 hours, but values
past `valid_until` are never served as usable statistics. There are at most 64
usage entries per cache and each serialized snapshot is limited to 2 MiB.
Cache keys include effective tenant/filter scope, dates, search, and aggregation
period. Authorization and parameter validation happen before lookup.

Active administrator snapshots refresh after one minute. A background tick runs every 30 seconds;
startup and business-day rollover warm the default organization dashboard.
A cold HTTP request waits at most one second for a load and then returns a status
such as `generating`. Each background task has a three-second deadline independent
of HTTP cancellation. Manual `refresh=true` schedules a refresh, retains the last
valid value, and is rate-limited to one attempt per 30 seconds.

Each cache object runs at most one local load. A five-second Redis token lock
merges loads for the same filter across replicas. Publication and release check
the lock token so an expired owner cannot overwrite a new owner's result.
There is currently no cross-filter, cross-replica global worker limit. Failure
retry is currently a fixed 30 seconds, not exponential backoff. Redis failure
allows bounded local loading and preserves a still-valid local result.

Responses include `snapshot_id`, `generated_at`, `valid_until`, and `status`.
Administrator/portal aggregate snapshots also report `source_mode` and
`business_timezone` (UTC). Materialized administrator snapshots expose
`pending_records` and `oldest_pending_at` for the authorized filter at generation.
The global bounded probes still constrain validity; their other-tenant counts
are not exported. Saturated probes withhold usable statistics.
Manual refresh schedules asynchronous work; these fields describe generation
time, not the current database tail.
Statuses include `ready`, `refreshing`, `refresh_failed`, `generating`,
`unavailable`, and `expired`. Failure retains the last valid result; expired
statistics are hidden rather than displayed as zeros. An exact source watermark (`source_version`)
and a guaranteed end-to-end lag (`source_lag`) and mutation-triggered invalidation are not yet
implemented; periodic refresh and validity checks provide the current mechanism.

## Details and Key lists

Raw request details stay live. `GET /admin/usage` defaults to today when both
dates are absent, reads `page_size + 1` records without a COUNT, and returns
`has_more` and `next_cursor`. Cursors use `(created_at, id)` and bind effective
filters. Bounded shallow offset paging remains available. `include_total=true`
retains the legacy exact-count path; the frontend does not request it.

`GET /admin/keys/options` reads only Key option metadata and supports search and
pagination. Full Key lists read metadata live and attach separate display
statistics: four-minute refresh, at most five-minute validity, 128 cached batches.
Statistics use daily counters plus pending rows, with precise raw-ledger corrections
for the rolling 30-day boundary. Cache scope is the sorted set of Key/organization
pairs and business date, not independently reusable per-Key entries.

## Verification

Run `go test ./...` from `backend`. For disposable MySQL and Redis integration
coverage with race detection, set `BOS_USAGE_DASHBOARD_TEST_DSN` and
`BOS_TEST_REDIS_ADDR` and run:

```sh
go test -count=1 -race ./internal/admin/... ./internal/user/... ./internal/platform/snapshot
```

Tests cover tied-timestamp pagination across physical tables, historical totals
and attribution, late commits, pending backlog, rolling boundaries, cache expiry,
cancellation, concurrency, capacity, Redis reuse, and stale lock owners.
Frontend checks include the full test suite, type checking, lint on changed files,
and a production build. These checks do not establish production P95 latency.
