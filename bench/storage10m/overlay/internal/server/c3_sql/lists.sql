-- name: events
SELECT e.id,n.name AS event,p.distinct_id,e.ts AS timestamp,e.properties
FROM events e {{index}}
JOIN event_names n ON n.id=e.name_id
JOIN people p ON p.id=e.person_id
WHERE e.project_id=?1 AND e.ts BETWEEN ?2 AND ?3
  {{filters}}
ORDER BY e.ts DESC,e.id DESC LIMIT ?;

-- name: by_person_index
INDEXED BY events_person

-- name: by_name
AND e.name_id=(SELECT id FROM event_names WHERE project_id=?1 AND name=?)

-- name: by_person
AND e.person_id=(SELECT id FROM people WHERE project_id=?1 AND distinct_id=?)

-- name: search
AND (instr(lower(n.name),lower(?))>0 OR instr(lower(p.distinct_id),lower(?))>0)

-- name: event_cursor
AND (e.ts,e.id)<(?,?)

-- name: event_total
SELECT coalesce(sum(live_n),0) FROM daily_totals
WHERE project_id=?1 AND day BETWEEN ?2 AND ?3;

-- name: people
SELECT distinct_id,event_count AS n,first_ts AS first_seen,last_ts AS last_seen
FROM people WHERE project_id=?1
  {{filters}}
ORDER BY last_ts DESC,distinct_id DESC LIMIT 31;

-- name: people_cursor
AND (last_ts,distinct_id)<(?,?)

-- name: people_total
SELECT coalesce((SELECT n FROM people_totals WHERE project_id=?1),0);

-- name: names
SELECT name FROM event_names WHERE project_id=?1 ORDER BY name;
