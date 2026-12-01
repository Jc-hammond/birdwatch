# C3 · Storage design at 10M

Use the indexed schema with a visitor-day cutoff index and an ordered Funnel merge. Keep the pure-Go ncruces driver, SQLite WAL, `synchronous=FULL`, and a 64 MiB writer cache and 8 MiB reader cache. Leave reader mmap disabled. The selected GitHub-hosted run passed the 300 ms median report budget, with Funnel at 222.60 ms. It stored 190.8 database bytes per event and captured 1,412 events/s. [Refined layout][cutoff]

Capture would need about 14.2× the measured throughput to reach 20,000 events/s. The measured driver and WAL settings leave that gap. A follow-up would need to reduce SQLite write amplification, for example by committing several validated HTTP batches in one transaction and acknowledging each batch only after the durable commit.

## Measurements

C1 measurements are from the original hosted PR #31 run. Only the README differs between that measured revision and the C1 head used for this spike. [PR #31][baseline]

Report cells give median / slowest in milliseconds from five HTTP samples.
The initial indexed runs use the seek-based Funnel in the main column. The
refined runs use the ordered merge. A dash denotes a query absent from that
run. Hosts ran one profile each on Linux x86-64, with four vCPUs, about 16 GB
RAM and ext4. The AMD EPYC model varied across jobs. Read small differences
between profiles in light of that hardware variance. The local replication
used an Apple M5 Pro with 64 GB RAM and APFS. The raw JSON records machine
details, commands, active PRAGMAs, exit codes and both UTC anchors.
[Raw results](../bench/storage10m/results.json)

| ID | Overview 30d | Events | People | Event names | Funnel | Overview 7d | Funnel grouped |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| C1 [#31][baseline] | 873.92 / 914.45 | 1.97 / 4.05 | 166.34 / 186.70 | 0.38 / 0.70 | 875.82 / 896.45 | — | — |
| Minimal / ncruces / mmap | 32646.03 / 32733.24 | 0.54 / 0.91 | 0.38 / 0.45 | 0.24 / 0.32 | 7882.63 / 7934.86 | 12285.99 / 12314.96 | — |
| Indexed / ncruces / defaults | 1.08 / 1.47 | 0.51 / 0.73 | 0.38 / 0.44 | 0.25 / 0.31 | 639.05 / 644.85 | 1450.25 / 1484.13 | 867.46 / 884.13 |
| Indexed / ncruces / cache | 1.43 / 2.13 | 0.66 / 0.93 | 0.48 / 0.58 | 0.30 / 0.41 | 834.71 / 840.65 | 1794.38 / 1818.42 | 1112.97 / 1121.49 |
| Indexed / ncruces / mmap | 1.59 / 2.59 | 0.82 / 1.05 | 0.58 / 0.64 | 0.38 / 0.52 | 966.46 / 982.34 | 2032.12 / 2081.86 | 1139.03 / 1158.51 |
| Indexed / ncruces / normal | 0.79 / 1.19 | 0.34 / 0.51 | 0.25 / 0.34 | 0.18 / 0.31 | 522.40 / 529.70 | 1031.63 / 1083.55 | 578.11 / 604.90 |
| Indexed / modernc / mmap | 1.38 / 2.62 | 0.67 / 1.06 | 0.49 / 0.57 | 0.32 / 0.38 | 741.31 / 757.69 | 1340.39 / 1389.16 | 677.90 / 680.36 |
| Indexed / mattn / mmap | 1.43 / 2.23 | 0.79 / 1.30 | 0.56 / 0.60 | 0.34 / 0.49 | 334.95 / 352.30 | 1129.51 / 1171.11 | 445.11 / 447.62 |
| Indexed / modernc / mmap / UUID | 1.05 / 1.35 | 0.52 / 0.90 | 0.37 / 0.44 | 0.30 / 0.43 | 680.47 / 695.35 | 1266.17 / 1292.19 | 602.51 / 612.13 |
| Cutoff + merge / ncruces / cache | 1.03 / 1.35 | 0.50 / 0.68 | 0.36 / 0.41 | 0.24 / 0.30 | 222.60 / 226.27 | 177.49 / 188.63 | — |
| Cutoff + merge / ncruces / mmap | 1.09 / 1.64 | 0.57 / 0.93 | 0.40 / 0.52 | 0.24 / 0.33 | 219.96 / 224.53 | 179.28 / 193.54 | — |
| Cutoff + merge (local Mac) | 0.53 / 0.75 | 0.20 / 0.29 | 0.15 / 0.20 | 0.10 / 0.15 | 121.69 / 125.10 | 80.97 / 82.42 | — |

| ID | Events/s | Peak RSS (bytes) | Database (bytes) | WAL (bytes) | DB bytes/event | DB + WAL bytes/event |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| C1 [#31][baseline] | 1,135 | 24,551,424 | 5,691,842,560 | 8,915,712 | 569.2 | 570.1 |
| Minimal / ncruces / mmap | 3,390 | 128,155,648 | 1,149,456,384 | 6,398,392 | 114.9 | 115.6 |
| Indexed / ncruces / defaults | 2,166 | 27,439,104 | 1,597,476,864 | 7,148,232 | 159.7 | 160.5 |
| Indexed / ncruces / cache | 2,300 | 127,324,160 | 1,597,145,088 | 7,016,392 | 159.7 | 160.4 |
| Indexed / ncruces / mmap | 2,481 | 127,373,312 | 1,596,743,680 | 7,238,872 | 159.7 | 160.4 |
| Indexed / ncruces / normal | 2,498 | 127,246,336 | 1,596,334,080 | 7,069,952 | 159.6 | 160.3 |
| Indexed / modernc / mmap | 1,742 | 422,572,032 | 1,597,046,784 | 7,131,752 | 159.7 | 160.4 |
| Indexed / mattn / mmap | 2,976 | 383,049,728 | 1,597,067,264 | 6,995,792 | 159.7 | 160.4 |
| Indexed / modernc / mmap / UUID | 2,453 | 386,478,080 | 2,550,501,376 | 7,078,192 | 255.1 | 255.8 |
| Cutoff + merge / ncruces / cache | 1,412 | 129,011,712 | 1,908,469,760 | 8,606,712 | 190.8 | 191.7 |
| Cutoff + merge / ncruces / mmap | 1,236 | 129,470,464 | 1,908,518,912 | 8,371,872 | 190.9 | 191.7 |
| Cutoff + merge (local Mac) | 3,425 | 142,262,272 | 1,908,985,856 | 8,400,712 | 190.9 | 191.7 |

| Refined layout | Overview 1d | Overview 14d |
| --- | ---: | ---: |
| Cutoff + merge / ncruces / cache | 181.12 / 184.54 | 176.92 / 197.00 |
| Cutoff + merge / ncruces / mmap | 178.34 / 188.69 | 175.90 / 176.98 |
| Cutoff + merge (local Mac) | 81.13 / 81.52 | 80.13 / 80.49 |

- The minimal layout reached 114.9 database bytes/event, and exact 30-day
  Overview took 32.6 seconds. The indexed gap histogram made the complete-day
  Overview cheap. The cutoff index removed repeated visitor lookups on the
  partial day. The Funnel merge replaced one index probe per entrant with
  two sequential index walks.
- The initial ncruces FULL and NORMAL mmap runs captured 2,481 and
  2,498 events/s on different CPUs. NORMAL carried the durability
  trade-off for a small observed difference. The refined cache and mmap profiles had worst report medians of
  222.60 and 219.96 ms, respectively.
- Adding a UUID to every event in the initial modernc layout increased storage
  from 159.7 to 255.1 database bytes/event.
  The 200-byte result applies to the standard fixture. Designs aiming at the
  same disk limit with UUIDs on every event would need a more compact exact
  receipt representation.
- These measurements use warmed reads after capture, with 20 evenly distributed
  event names and the default report filters. Skewed Funnel steps, selective
  substring searches and concurrent reads and writes need their own measurements.

### Reproduce

Build the dashboard with Go 1.26.0, Node 24, JDK 17 and the Android prerequisites
from [the README](../README.md). Use an idle Linux host with local disk.

```sh
make build
bash bench/storage10m/run.sh 10000000
```

The runner builds the recommended ncruces profile from [the pinned C1
revision][c1-source] in a temporary directory. It applies [the C1 patch] and
copies [the benchmark overlay] into that directory. The overlay keeps C1's
HTTP capture validation and clock handling and supplies the spike's schema,
writes, reports and fixture checks. The bench uses four clients, batches of
100, five samples per report, 60-second client deadlines and a 300 ms median
budget. It prints JSON and reports the effective SQLite settings on stderr.

To replay a recorded measurement, check out the revision below, run
`make build` and use that run's `command` in the [raw results]. The historical
mattn profile also needs a C compiler.

| Recorded run | Source revision |
| --- | --- |
| C1 baseline | [`2621ddf`][baseline-source] |
| Initial driver, settings and schema matrix | [`04804be`][matrix-source] |
| Hosted cutoff index and Funnel merge | [`57b85f3`][cutoff-source] |
| Local replication | [`d18ddc2`][local-source] |

The fixture spans 30 UTC days and 20 event names with small `{"screen":n}`
properties. C1's seeded sample yields 999,956 distinct visitors from a pool
of 1M. C3 assigns every visitor an event before continuing the seeded sampling.
It checks capture acknowledgements, the 30-day Overview counts, both
unfiltered list totals and the merged Funnel against a seek-based query.
Shorter Overview windows test the elapsed-time cutoff in populated previous
periods. The standard fixture omits UUIDs. The sensitivity run uses
36-character UUIDs with sequential prefixes.

### Settings and drivers

| Profile | Journal | Writer sync | Writer / reader page cache | Reader mmap cap |
| --- | --- | --- | --- | --- |
| `default` | WAL | FULL | SQLite defaults | Driver default |
| `cache` | WAL | FULL | 64 MiB / 8 MiB | Driver default |
| `mmap` | WAL | FULL | 64 MiB / 8 MiB | 256 MiB |
| `normal` | WAL | NORMAL | 64 MiB / 8 MiB | 256 MiB |

All compact measurements use one immediate writer, one read-only connection,
foreign keys on the writer, the C1 busy timeout, and SQLite's default
checkpoint and page size. Apply connection-local settings to each new
physical connection. WAL with `synchronous=NORMAL` can lose recent commits
across power loss. Keep `FULL` for capture acknowledgements.
[SQLite PRAGMA synchronous](https://sqlite.org/pragma.html#pragma_synchronous)

| Driver | Build | A1 authorization and deadlines |
| --- | --- | --- |
| ncruces v0.37.0 | Pure Go | `Conn.SetAuthorizer` exposes database and view of origin. `Conn.SetInterrupt` accepts a context. [Pinned API](https://pkg.go.dev/github.com/ncruces/go-sqlite3@v0.37.0#Conn.SetAuthorizer) |
| modernc v1.64.0 | Pure Go | `AuthorizerRegisterer` exposes database and view of origin on a physical connection. Use a per-driver hook and context-bound queries. [Pinned API](https://pkg.go.dev/modernc.org/sqlite@v1.64.0#AuthorizerRegisterer) |
| mattn v1.14.53 | CGO | The callback exposes three strings and omits the originating view argument needed by this A1 design. [Pinned callback](https://github.com/mattn/go-sqlite3/blob/v1.14.53/callback.go#L79) |

A1 can use a dedicated read-only connection with project-scoped views and an
authorizer that permits base-table reads only when SQLite identifies the
approved view. Install the policy before preparation and keep it installed
through stepping. A1 also needs operation and function restrictions, query
deadlines, and a row cap. This spike checks driver support for that design.
[SQLite's authorizer interface](https://sqlite.org/c3ref/set_authorizer.html)

## Schema

Store UTC timestamps as integer microseconds and properties as JSON text.
Increasing event IDs break timestamp ties. Each report uses one read snapshot.
The [schema and trigger SQL] defines the columns, keys and indexes.

| Tables | Keys and purpose |
| --- | --- |
| `projects`, `event_names` | Project metadata and one numeric ID per event name within each project. |
| `events` | Compact name and visitor references. `events_uuid` enforces per-project uniqueness for supplied UUIDs. `events_time` orders pages, `events_person` supports visitor filters and `events_funnel` orders each step by visitor and time. |
| `people`, `people_totals` | One row per project visitor with first seen, last seen and event count. `people_recent` orders pages. A trigger maintains the project count. |
| `daily_totals`, `daily_events` | Project-and-UTC-day counts for Overview, list totals and top events. |
| `visitor_days`, `visitor_gaps` | One row per active visitor-day with its earliest visit and predecessor day. `visitor_days_cutoff` covers partial-day counts. The gap histogram counts visitor-days by day and predecessor. |

The [capture SQL] stages accepted events in request order, resolves project
names and visitors and updates raw events and rollups in one transaction.
When a visitor-day arrives out of order, the trigger rewires the next active
day and its gap. A visitor contributes to a window's exact unique count when
their predecessor day is earlier than the window. To get a single day's
unique count, sum all of that day's gaps.

The minimal experiment scanned raw events for exact visitors. The first indexed
layout added the Funnel index and gap histogram. The recommended layout adds
the visitor-day cutoff index for elapsed-time comparisons.

## Report queries

The links point to the exact statements used by the runner. The report handler
binds project IDs, bounds, filters and cursors as SQL parameters.

- **Overview** For 1, 7, 14 or 30 days, use the current UTC window and shift the
  elapsed cutoff back by the same number of days for the comparison. Read
  complete days from `daily` and `daily_exact`. On a partial final day,
  `partial_exact` counts eligible visitors using the cutoff index and
  `partial_names` counts events and page views from raw rows. Fill empty days
  with zeroes, count both `page_view` and `$pageview`, and derive the average
  from the exact totals. `top` includes partial-day counts when applicable.
  Use the Events query with a limit of five for recent rows. [Overview SQL]
- **Events** Traverse newest first by `(ts,id)` with optional name, visitor
  and substring predicates. Use `events_person` when filtering by visitor.
  On later pages, seek below the last displayed tuple. Fetch 31 rows to
  determine whether there is a next page. [Events SQL]
- **People** Page by descending `(last_ts,distinct_id)` and return each
  visitor's retained event count, first seen and last seen. [People SQL]
- **Event names** Read the project's name dictionary in name order. [Event names SQL]
- **Funnel** Resolve both names within the project. Open two ordered scans in
  the same read snapshot and take the first row for each entrant from the
  first stream. Advance the second stream to that visitor and count a
  conversion if a second step sorts after the entrant's `(ts,id)`. This
  covers tied timestamps and repeated step names. [Funnel SQL]
- **List totals** Sum up to 30 daily rows for the first unfiltered Events page
  when its cutoff includes the full day in the snapshot. The first People
  page reads a single project counter. [Events total SQL] · [People total SQL]

## C11, C12 and the retention boundary

- **C11** Use one initial schema and one migration with the selected driver
  and a single write transaction path. Replace the string timestamp and
  repeated names in the event indexes, the unconditionally populated UUID
  constraint, `events_project_sequence`, `daily_people`, its extra indexes
  and its link/rollup triggers. Retire cursor revision and deleted-ID
  bookkeeping with the snapshot cursor in C12.
- **C12** Build the reports on these queries and delete the old snapshot
  reconciliation and filtered-total scans. Check all four windows and the
  ordered-funnel edge cases. Use the full 10M hosted run to decide when the
  300 ms nightly gate can be enforced.
- **Retention boundary** Expiry must remove person-linked raw events, visitor-day
  rows and UUIDs, and repair live summaries. Erasure can subtract retained
  activity while those links still exist. Anonymous daily counts can survive
  expiry. Anonymized days cannot supply an exact cross-day union of visitors,
  retroactive per-person corrections, or a subday cut-off. Specify the report
  treatment of those days and the lifetime of retry receipts in C13. The
  timings use live data before any retention sweep.

## Verification

```sh
BIRDWATCH_SERVER_CMD=./build/birdwatch go test -count=1 ./...
BIRDWATCH_SERVER_CMD=./build/birdwatch go run ./bench --events 2000000 --json --budget-ms 300
```

The HTTP contract suite passed against the C1 binary. The unchanged 2M gate
passed locally with a worst median of 105.96 ms (Overview). The full benchmark
output is in the [raw results](../bench/storage10m/results.json).

[baseline]: https://github.com/Jc-hammond/birdwatch/pull/31#hosted-benchmarks
[matrix]: https://github.com/Jc-hammond/birdwatch/actions/runs/46719741511
[cutoff]: https://github.com/Jc-hammond/birdwatch/actions/runs/46721312985

[c1-source]: https://github.com/Jc-hammond/birdwatch/tree/754bc73bed21379dee333bddfa1ba77e44e6e98d
[baseline-source]: https://github.com/Jc-hammond/birdwatch/tree/2621ddf005eff2a5986c8d7574faac40034de66a
[matrix-source]: https://github.com/Jc-hammond/birdwatch/tree/04804bec518ba34999f3e4b355b1e2fed0f76b21
[cutoff-source]: https://github.com/Jc-hammond/birdwatch/tree/57b85f30d1261f3cb393ec895bebc32b27e16e92
[local-source]: https://github.com/Jc-hammond/birdwatch/tree/d18ddc29889eb4b875b9bff53490a9a0f0260298
[raw results]: ../bench/storage10m/results.json
[the C1 patch]: ../bench/storage10m/c1.patch
[the benchmark overlay]: ../bench/storage10m/overlay
[schema and trigger SQL]: ../bench/storage10m/overlay/internal/storage/c3_schema.sql
[capture SQL]: ../bench/storage10m/overlay/internal/server/c3_sql/capture.sql
[Overview SQL]: ../bench/storage10m/overlay/internal/server/c3_sql/overview.sql
[Events SQL]: ../bench/storage10m/overlay/internal/server/c3_sql/lists.sql#L1-L23
[Events total SQL]: ../bench/storage10m/overlay/internal/server/c3_sql/lists.sql#L25-L27
[People SQL]: ../bench/storage10m/overlay/internal/server/c3_sql/lists.sql#L29-L36
[People total SQL]: ../bench/storage10m/overlay/internal/server/c3_sql/lists.sql#L38-L39
[Event names SQL]: ../bench/storage10m/overlay/internal/server/c3_sql/lists.sql#L41-L42
[Funnel SQL]: ../bench/storage10m/overlay/internal/server/c3_sql/funnel.sql
