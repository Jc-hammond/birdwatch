-- name: has_later
SELECT EXISTS(SELECT 1 FROM events
  WHERE project_id=?1 AND ts>?2 AND ts<?3);

-- name: daily
SELECT day,n,pages FROM daily_totals
WHERE project_id=?1 AND day BETWEEN ?2 AND ?3
ORDER BY day;

-- name: daily_exact
SELECT day, sum(n) AS people, sum(n) FILTER (WHERE previous_day<?2) AS new_people
FROM visitor_gaps
WHERE project_id=?1 AND day BETWEEN ?2 AND ?3
GROUP BY day;

-- name: partial_exact
SELECT count(*) AS people, count(*) FILTER (WHERE previous_day<?4) AS new_people
FROM visitor_days INDEXED BY visitor_days_cutoff
WHERE project_id=?1 AND day=?2 AND first_us<=?3;

-- name: partial_names
SELECT c.name_id,c.n,n.name FROM (
  SELECT name_id, count(*) AS n FROM events INDEXED BY events_time
  WHERE project_id=:project AND ts BETWEEN :cutoff_start AND :cutoff_end GROUP BY name_id
) c JOIN event_names n ON n.id=c.name_id;

-- name: top
WITH counts AS (
  SELECT name_id,n FROM daily_events WHERE project_id=:project AND day BETWEEN :first_day AND :last_day
  {{partial}}
)
SELECT name AS event, sum(counts.n) AS n
FROM counts JOIN event_names ON event_names.id=counts.name_id
GROUP BY counts.name_id ORDER BY n DESC, event LIMIT 5;
