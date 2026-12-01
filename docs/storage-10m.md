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
| cutoff-Indexed / ncruces / cache | 1.03 / 1.35 | 0.50 / 0.68 | 0.36 / 0.41 | 0.24 / 0.30 | 222.60 / 226.27 | 177.49 / 188.63 | — |
| cutoff-Indexed / ncruces / mmap | 1.09 / 1.64 | 0.57 / 0.93 | 0.40 / 0.52 | 0.24 / 0.33 | 219.96 / 224.53 | 179.28 / 193.54 | — |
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
| cutoff-Indexed / ncruces / cache | 1,412 | 129,011,712 | 1,908,469,760 | 8,606,712 | 190.8 | 191.7 |
| cutoff-Indexed / ncruces / mmap | 1,236 | 129,470,464 | 1,908,518,912 | 8,371,872 | 190.9 | 191.7 |
| Cutoff + merge (local Mac) | 3,425 | 142,262,272 | 1,908,985,856 | 8,400,712 | 190.9 | 191.7 |

| Refined layout | Overview 1d | Overview 14d |
| --- | ---: | ---: |
| cutoff-Indexed / ncruces / cache | 181.12 / 184.54 | 176.92 / 197.00 |
| cutoff-Indexed / ncruces / mmap | 178.34 / 188.69 | 175.90 / 176.98 |
| Cutoff + merge (local Mac) | 81.13 / 81.52 | 80.13 / 80.49 |

- The minimal layout reached 114.9 database bytes/event, and exact 30-day
  Overview took 32.6 seconds. The indexed gap histogram made the complete-day
  Overview cheap. The cutoff index removed repeated visitor lookups on the
  partial day. The Funnel merge replaced one index probe per entrant with
  two sequential index walks.
- The initial ncruces FULL and NORMAL mmap runs captured 2,481 and
  2,498 events/s on different CPUs. NORMAL carried the durability
  trade-off for a small observed difference. The refined cache and mmap profiles had worst report medians of 222.60 and 219.96 ms, respectively.
- Adding a UUID to every event in the initial modernc layout increased storage
  from 159.7 to 255.1 database bytes/event.
  The 200-byte result applies to the standard fixture. Designs aiming at the
  same disk limit with UUIDs on every event would need a more compact exact
  receipt representation.
- These measurements use warmed reads after capture, with 20 evenly distributed
  event names and the default report filters. Skewed Funnel steps, selective
  substring searches and concurrent reads and writes need their own measurements.

### Reproduce

Use the C3 PR checkout, Go 1.26.0, Node 24, JDK 17 and the Android
prerequisites for `make build`. Run on an idle Linux host with local disk.
Only the mattn comparison needs a C compiler. Run each command on its
own machine or run them sequentially. Each hosted comparison used one
`ubuntu-latest` job per command. The initial matrix used the indexed layout
before adding the cutoff index. Check out its pinned commit,
`04804bec518ba34999f3e4b355b1e2fed0f76b21`, to repeat that matrix. Use this PR
checkout for the two refined-layout commands. [Initial matrix][matrix] ·
[Refined layout][cutoff]

```sh
make build

# C1 as shipped on the PR branch
BIRDWATCH_SERVER_CMD=./build/birdwatch go run ./bench \
  --events 10000000 --json --budget-ms 300

# C3 measurements
bash bench/storage10m/run.sh minimal ncruces mmap    10000000 standard
bash bench/storage10m/run.sh indexed ncruces default 10000000 standard
bash bench/storage10m/run.sh indexed ncruces cache   10000000 standard
bash bench/storage10m/run.sh indexed ncruces mmap    10000000 standard
bash bench/storage10m/run.sh indexed ncruces normal  10000000 standard
bash bench/storage10m/run.sh indexed modernc mmap    10000000 standard
bash bench/storage10m/run.sh indexed modernc mmap    10000000 uuid
bash bench/storage10m/run.sh indexed mattn   mmap    10000000 standard

# Refined indexed layout in this PR
bash bench/storage10m/run.sh indexed ncruces cache 10000000 standard merge
bash bench/storage10m/run.sh indexed ncruces mmap  10000000 standard merge
```

The helper copies the C1 source and the make-built dashboard to a temporary
tree. It uses C1's HTTP capture handler, validation, clock handling and request
limits, then replaces the SQL writer and report handlers in that copy. The
prototype covers the benchmark routes and dataset. It uses the production
bench's four clients, batches of 100, five samples per report, 60-second client
deadlines, JSON output and the 300 ms median budget. The compact binary allows
55 seconds for each read snapshot so a slow report can be measured. The
helper emits JSON before returning a failing budget status. Its stderr reports
the effective SQLite settings.

The fixture has 20 event names, 30 UTC days and small `{"screen":n}`
properties. C1 draws from a pool of 1M, which yields 999,956 distinct
visitors in the seeded fixture. C3 assigns each visitor an
event in the first million, then uses the original seeded sampling for the
rest. The benchmark checks all acknowledgements, the 30-day Overview's event
and unique visitor counts, and both unfiltered list totals. The refined layout also checks stream-merge
Funnel results against the seek-based query and times all four Overview
windows. The shorter Overview windows read populated previous periods with
an elapsed-time cutoff. The UTC
anchor and the clock at report time determine how much of that boundary day
is included. Standard measurements omit the optional UUID as C1's fixture
does. The UUID sensitivity run uses 36-character IDs with a sequential
prefix, so it estimates storage overhead with locality in the unique index.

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

Use compact project-scoped name and visitor dictionaries, UTC microseconds,
and ordinary JSON text. Keep the project and UUID unique for events that
include a UUID. Event IDs increase across committed inserts and break ties
when timestamps match. Each report takes one SQLite read snapshot.

The [executable DDL](../bench/storage10m/schema.sql) specifies the columns,
foreign keys, indexes and triggers. The minimal layout uses the first part
of the schema through `daily_events`. The indexed layout adds the funnel
index, `visitor_days`, and the gap histogram. The refined indexed layout also stores the first
visit within each day and indexes that cutoff with the predecessor day.
Its full SQL is below.

```sql
CREATE TABLE projects (
  id INTEGER PRIMARY KEY,
  name TEXT NOT NULL,
  write_key TEXT UNIQUE,
  created_at TEXT NOT NULL,
  sample_as_of TEXT
);
CREATE TABLE event_names (
  id INTEGER PRIMARY KEY,
  project_id INTEGER NOT NULL REFERENCES projects(id),
  name TEXT NOT NULL,
  UNIQUE (project_id, name)
);
CREATE TABLE people (
  id INTEGER PRIMARY KEY,
  project_id INTEGER NOT NULL REFERENCES projects(id),
  distinct_id TEXT NOT NULL,
  first_ts INTEGER NOT NULL,
  last_ts INTEGER NOT NULL,
  event_count INTEGER NOT NULL,
  UNIQUE (project_id, distinct_id)
);
CREATE INDEX people_recent ON people(project_id, last_ts DESC, distinct_id DESC);
CREATE TABLE people_totals (
  project_id INTEGER PRIMARY KEY REFERENCES projects(id),
  n INTEGER NOT NULL
);
CREATE TRIGGER count_person AFTER INSERT ON people BEGIN
  INSERT INTO people_totals VALUES (NEW.project_id, 1)
  ON CONFLICT(project_id) DO UPDATE SET n=n+1;
END;

CREATE TABLE events (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  project_id INTEGER NOT NULL REFERENCES projects(id),
  name_id INTEGER NOT NULL REFERENCES event_names(id),
  person_id INTEGER NOT NULL REFERENCES people(id),
  ts INTEGER NOT NULL,
  properties TEXT NOT NULL,
  uuid TEXT
);
CREATE UNIQUE INDEX events_uuid ON events(project_id, uuid) WHERE uuid IS NOT NULL;
CREATE INDEX events_time ON events(project_id, ts, id, person_id, name_id);
CREATE INDEX events_person ON events(project_id, person_id, ts, id);

CREATE TABLE daily_totals (
  project_id INTEGER NOT NULL REFERENCES projects(id),
  day INTEGER NOT NULL,
  n INTEGER NOT NULL,
  pages INTEGER NOT NULL,
  live_n INTEGER NOT NULL,
  PRIMARY KEY(project_id, day)
) WITHOUT ROWID;
CREATE TABLE daily_events (
  project_id INTEGER NOT NULL REFERENCES projects(id),
  day INTEGER NOT NULL,
  name_id INTEGER NOT NULL REFERENCES event_names(id),
  n INTEGER NOT NULL,
  PRIMARY KEY(project_id, day, name_id)
) WITHOUT ROWID;

-- indexed
CREATE INDEX events_funnel ON events(project_id, name_id, person_id, ts, id);
CREATE TABLE visitor_days (
  project_id INTEGER NOT NULL REFERENCES projects(id),
  person_id INTEGER NOT NULL REFERENCES people(id),
  day INTEGER NOT NULL,
  first_us INTEGER NOT NULL,
  previous_day INTEGER NOT NULL DEFAULT -2147483648,
  PRIMARY KEY(project_id, person_id, day)
) WITHOUT ROWID;
CREATE INDEX visitor_days_cutoff ON visitor_days(project_id, day, first_us, previous_day);
CREATE TABLE visitor_gaps (
  project_id INTEGER NOT NULL REFERENCES projects(id),
  day INTEGER NOT NULL,
  previous_day INTEGER NOT NULL,
  n INTEGER NOT NULL,
  PRIMARY KEY(project_id, day, previous_day)
) WITHOUT ROWID;
CREATE TRIGGER link_visit_day AFTER INSERT ON visitor_days BEGIN
  INSERT INTO visitor_gaps
  SELECT NEW.project_id, day, previous_day, change
  FROM (
    WITH neighbors AS MATERIALIZED (
      SELECT coalesce((
        SELECT max(day) FROM visitor_days
        WHERE project_id=NEW.project_id AND person_id=NEW.person_id AND day<NEW.day
      ), -2147483648) AS previous, (
        SELECT min(day) FROM visitor_days
        WHERE project_id=NEW.project_id AND person_id=NEW.person_id AND day>NEW.day
      ) AS next
    )
    SELECT NEW.day AS day, previous AS previous_day, 1 AS change FROM neighbors
    UNION ALL SELECT next, previous, -1 FROM neighbors WHERE next IS NOT NULL
    UNION ALL SELECT next, NEW.day, 1 FROM neighbors WHERE next IS NOT NULL
  )
  WHERE true
  ON CONFLICT(project_id, day, previous_day) DO UPDATE SET n=n+excluded.n;
  UPDATE visitor_days SET previous_day=coalesce((
    SELECT max(day) FROM visitor_days
    WHERE project_id=NEW.project_id AND person_id=NEW.person_id AND day<NEW.day
  ), -2147483648)
  WHERE project_id=NEW.project_id AND person_id=NEW.person_id AND day=NEW.day;
  UPDATE visitor_days SET previous_day=NEW.day
  WHERE project_id=NEW.project_id AND person_id=NEW.person_id AND day=(
    SELECT min(day) FROM visitor_days
    WHERE project_id=NEW.project_id AND person_id=NEW.person_id AND day>NEW.day
  );
END;
```

The [capture statements](../bench/storage10m/write.sql) stage accepted rows
in order, resolve names and visitors in their project, and update raw events
and all summaries in the same commit. Build the accepted set in request
order so a duplicate within a batch leaves the first accepted copy intact.
A failed transaction leaves the summaries and raw rows together.

Each visitor contributes one `visitor_days` row per UTC day. Store the earliest
visit as microseconds since midnight, even when a late capture moves it
earlier. Keep the predecessor on that row for partial-day reads. A gap row counts
how many people visited on `day` with their previous activity on
`previous_day`. Inserting a day adds one gap and updates the next active day and its gap
when present. A day contributes to a window's exact unique count if its
predecessor precedes the first day of the window. Daily uniques sum all gaps
for that day. This exchanges a small amount of work on each new visitor-day
for a read over the small histogram. The minimal layout serves the same
counts by scanning raw events.

## Report queries

These statements use the static fragments in the
[executable query file](../bench/storage10m/reports.sql). Parameters are
bound values. Choose the optional predicates from the report's known
filters. `project_id` comes from the authorized route.

### Overview

For 1, 7, 14 or 30 days, use the UTC day containing the snapshot as the
end day. The previous window uses the same elapsed cutoff shifted back by
the selected number of days. Read both windows in the same transaction.
If a final UTC day contains events after its cutoff, read its eligible
subset from raw rows and read the preceding full days from the rollups.
Fill missing days with zeroes in the current series, and compute totals
from the rows returned. Derive the events-per-visitor average from the
exact counts. Both `page_view` and `$pageview` count as views.

```sql
-- :end_us is inclusive, :next_day_us is exclusive.
SELECT EXISTS(SELECT 1 FROM events
  WHERE project_id=:project AND ts>:end_us AND ts<:next_day_us);

SELECT day,n,pages FROM daily_totals
WHERE project_id=:project AND day BETWEEN :first_day AND :last_full_day
ORDER BY day;

SELECT day, sum(n) AS people,
       sum(n) FILTER (WHERE previous_day<:first_day) AS new_people
FROM visitor_gaps
WHERE project_id=:project AND day BETWEEN :first_day AND :last_full_day
GROUP BY day;
```

Sum `new_people` across the full days. For the partial day, seek to the last
eligible first visit. The cutoff index covers the daily and window-level
unique counts. Use the raw time index for the event counts by name. Summing
those name counts yields the final day's events and page views.

```sql
SELECT count(*) AS people, count(*) FILTER (WHERE previous_day<:first_day) AS new_people
FROM visitor_days INDEXED BY visitor_days_cutoff
WHERE project_id=:project AND day=:end_day AND first_us<=:end_us_in_day;

SELECT c.name_id,c.n,n.name FROM (
  SELECT name_id, count(*) AS n FROM events INDEXED BY events_time
  WHERE project_id=:project AND ts BETWEEN :day_start_us AND :end_us
  GROUP BY name_id
) c JOIN event_names n ON n.id=c.name_id;
```

For the top five, include the partial day's name counts with `UNION ALL`
when that scan is used. The five newest rows use the Events query below
with a limit of five and the window bounds.

```sql
WITH counts AS (
  SELECT name_id,n FROM daily_events
  WHERE project_id=:project AND day BETWEEN :first_day AND :last_full_day
  -- For a partial day, UNION ALL its name_id and n from the query above.
)
SELECT name AS event, sum(counts.n) AS n
FROM counts JOIN event_names ON event_names.id=counts.name_id
GROUP BY counts.name_id ORDER BY n DESC, event LIMIT 5;
```

### Events

Use the time index for newest-first traversal. Use `INDEXED BY events_person`
on `e` when the visitor predicate is present. Append each requested filter,
then append the cursor predicate only on later pages. Use the 31st row to
decide whether to expose a next cursor. Convert times to UTC when serializing.

```sql
SELECT e.id,n.name AS event,p.distinct_id,e.ts AS timestamp,e.properties
FROM events e
JOIN event_names n ON n.id=e.name_id
JOIN people p ON p.id=e.person_id
WHERE e.project_id=:project AND e.ts BETWEEN :start_us AND :end_us
  -- Name    AND e.name_id=(SELECT id FROM event_names WHERE project_id=:project AND name=:name)
  -- Visitor AND e.person_id=(SELECT id FROM people WHERE project_id=:project AND distinct_id=:visitor)
  -- Search  AND (instr(lower(n.name),lower(:q))>0 OR instr(lower(p.distinct_id),lower(:q))>0)
  -- Cursor  AND (e.ts,e.id)<(:last_us,:last_id)
ORDER BY e.ts DESC,e.id DESC LIMIT 31;
```

### People

Return retained visitors ordered by their most recent activity, with event
count and first and last seen across retained events. On later pages, apply
the cursor from the last displayed row.

```sql
SELECT distinct_id,event_count AS n,first_ts AS first_seen,last_ts AS last_seen
FROM people WHERE project_id=:project
  -- Cursor AND (last_ts,distinct_id)<(:last_us,:last_visitor)
ORDER BY last_ts DESC,distinct_id DESC LIMIT 31;
```

### Event names

```sql
SELECT name FROM event_names WHERE project_id=:project ORDER BY name;
```

### Funnel

Resolve both names to IDs within the project, then bind one name to each of
two ordered index scans.

```sql
SELECT coalesce((SELECT id FROM event_names WHERE project_id=:project AND name=:first),0),
       coalesce((SELECT id FROM event_names WHERE project_id=:project AND name=:second),0);

SELECT person_id,ts,id FROM events INDEXED BY events_funnel
WHERE project_id=:project AND name_id=:name_id AND ts BETWEEN :start_us AND :end_us
ORDER BY person_id,ts,id;
```

Use both cursors in the same read-only snapshot. Count one entrant for the
first row of each visitor in the first stream. Advance the second stream to
that visitor and count a conversion if any of their second rows sorts after
the entrant's `(ts,id)`. This handles equal timestamps and a repeated step
name. The merge holds one row from each stream. Use the driver's native
integer column reader to avoid allocating and converting an SQL value for
each column of each event.

### List totals

For the first unfiltered Events page with complete daily totals, scan at most
30 summaries. This also applies to today's live window when the query snapshot
contains only already accepted event times. Omit the Events total for name,
visitor or search filters and for a cut-off day with more rows after the bound.
For the first People page, the project count is a primary-key lookup.

```sql
SELECT coalesce(sum(live_n),0) FROM daily_totals
WHERE project_id=:project AND day BETWEEN :first_day AND :last_day;

SELECT coalesce((SELECT n FROM people_totals WHERE project_id=:project),0);
```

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
