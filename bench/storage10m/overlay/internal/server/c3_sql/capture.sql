-- name: duplicate
SELECT EXISTS(SELECT 1 FROM events WHERE project_id=?1 AND uuid=?2);

-- name: reset
CREATE TEMP TABLE IF NOT EXISTS incoming (
  seq INTEGER PRIMARY KEY, name TEXT, person TEXT, ts INTEGER, day INTEGER, properties TEXT, uuid TEXT
);
DELETE FROM incoming;

-- name: stage
INSERT INTO incoming
SELECT key, value->>0, value->>1, value->>2, value->>3, value->4, value->>5 FROM json_each(?1);

-- name: apply
INSERT INTO event_names(project_id, name)
SELECT DISTINCT ?1, name FROM incoming WHERE true
ON CONFLICT(project_id, name) DO NOTHING;
INSERT INTO people(project_id, distinct_id, first_ts, last_ts, event_count)
SELECT ?1, person, min(ts), max(ts), count(*) FROM incoming GROUP BY person
ON CONFLICT(project_id, distinct_id) DO UPDATE SET
  first_ts=min(first_ts,excluded.first_ts), last_ts=max(last_ts,excluded.last_ts),
  event_count=event_count+excluded.event_count;
INSERT INTO events(project_id, name_id, person_id, ts, properties, uuid)
SELECT ?1, n.id, p.id, i.ts, i.properties, i.uuid
FROM incoming i
JOIN event_names n ON n.project_id=?1 AND n.name=i.name
JOIN people p ON p.project_id=?1 AND p.distinct_id=i.person
ORDER BY i.seq;
INSERT INTO daily_totals(project_id, day, n, pages, live_n)
SELECT ?1, day, count(*), sum(name IN ('page_view','$pageview')), count(*) FROM incoming GROUP BY day
ON CONFLICT(project_id, day) DO UPDATE SET
  n=n+excluded.n, pages=pages+excluded.pages, live_n=live_n+excluded.live_n;
INSERT INTO daily_events(project_id, day, name_id, n)
SELECT ?1, i.day, n.id, count(*) FROM incoming i
JOIN event_names n ON n.project_id=?1 AND n.name=i.name
GROUP BY i.day,n.id
ON CONFLICT(project_id, day, name_id) DO UPDATE SET n=n+excluded.n;
INSERT INTO visitor_days(project_id,person_id,day,first_us)
SELECT ?1, p.id, i.day, min(i.ts)-i.day*86400000000
FROM incoming i JOIN people p ON p.project_id=?1 AND p.distinct_id=i.person
GROUP BY p.id,i.day ORDER BY p.id,i.day
ON CONFLICT(project_id, person_id, day) DO UPDATE SET first_us=excluded.first_us
WHERE excluded.first_us<visitor_days.first_us;
