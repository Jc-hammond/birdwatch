-- has_later
SELECT EXISTS(SELECT 1 FROM events
  WHERE project_id=?1 AND ts>?2 AND ts<?3);

-- daily
SELECT day,n,pages FROM daily_totals
WHERE project_id=?1 AND day BETWEEN ?2 AND ?3
ORDER BY day;

-- daily_exact
SELECT day, sum(n) AS people, sum(n) FILTER (WHERE previous_day<?2) AS new_people
FROM visitor_gaps
WHERE project_id=?1 AND day BETWEEN ?2 AND ?3
GROUP BY day;

-- daily_scan
SELECT ts/86400000000-(ts%86400000000<0) AS day, count(DISTINCT person_id) AS people
FROM events INDEXED BY events_time
WHERE project_id=?1 AND ts BETWEEN ?2 AND ?3 GROUP BY day;

-- unique_scan
SELECT count(DISTINCT person_id) FROM events INDEXED BY events_time
WHERE project_id=?1 AND ts BETWEEN ?2 AND ?3;

-- partial_exact
SELECT count(*) AS people, count(*) FILTER (WHERE previous_day<?4) AS new_people
FROM visitor_days INDEXED BY visitor_days_cutoff
WHERE project_id=?1 AND day=?2 AND first_us<=?3;

-- partial_names
SELECT c.name_id,c.n,n.name FROM (
  SELECT name_id, count(*) AS n FROM events INDEXED BY events_time
  WHERE project_id=?1 AND ts BETWEEN ?2 AND ?3 GROUP BY name_id
) c JOIN event_names n ON n.id=c.name_id;

-- top
WITH counts AS (
  SELECT name_id,n FROM daily_events WHERE project_id=?1 AND day BETWEEN ?2 AND ?3
  {{partial}}
)
SELECT name AS event, sum(counts.n) AS n
FROM counts JOIN event_names ON event_names.id=counts.name_id
GROUP BY counts.name_id ORDER BY n DESC, event LIMIT 5;

-- events
SELECT e.id,n.name AS event,p.distinct_id,e.ts AS timestamp,e.properties
FROM events e {{index}}
JOIN event_names n ON n.id=e.name_id
JOIN people p ON p.id=e.person_id
WHERE e.project_id=?1 AND e.ts BETWEEN ?2 AND ?3
  {{filters}}
ORDER BY e.ts DESC,e.id DESC LIMIT {{limit}};

-- event_total
SELECT coalesce(sum(live_n),0) FROM daily_totals
WHERE project_id=?1 AND day BETWEEN ?2 AND ?3;

-- people
SELECT distinct_id,event_count AS n,first_ts AS first_seen,last_ts AS last_seen
FROM people WHERE project_id=?1
  {{filters}}
ORDER BY last_ts DESC,distinct_id DESC LIMIT 31;

-- people_total
SELECT coalesce((SELECT n FROM people_totals WHERE project_id=?1),0);

-- names
SELECT name FROM event_names WHERE project_id=?1 ORDER BY name;

-- funnel
WITH starts AS (
  SELECT person_id, min(ts) AS ts FROM events INDEXED BY {{first_index}}
  WHERE project_id=?1 AND name_id=?2 AND ts BETWEEN ?4 AND ?5 GROUP BY person_id
)
SELECT count(*), coalesce(sum(EXISTS (
  SELECT 1 FROM events e INDEXED BY {{next_index}}
  WHERE e.project_id=?1 AND e.name_id=?3 AND e.person_id=s.person_id AND e.ts BETWEEN s.ts AND ?5
    AND (e.ts>s.ts OR e.id>(
      SELECT min(a.id) FROM events a INDEXED BY {{next_index}}
      WHERE a.project_id=?1 AND a.name_id=?2 AND a.person_id=s.person_id AND a.ts=s.ts
    ))
)),0)
FROM starts s;

-- funnel_grouped
WITH steps AS (
  SELECT person_id,ts,1 AS step FROM events INDEXED BY events_funnel
  WHERE project_id=?1 AND name_id=?2 AND ts BETWEEN ?4 AND ?5
  UNION ALL
  SELECT person_id,ts,2 AS step FROM events INDEXED BY events_funnel
  WHERE project_id=?1 AND name_id=?3 AND ts BETWEEN ?4 AND ?5
), extrema AS (
  SELECT person_id,min(ts) FILTER (WHERE step=1) AS first_ts,
                   max(ts) FILTER (WHERE step=2) AS last_ts
  FROM steps GROUP BY person_id HAVING first_ts IS NOT NULL
)
SELECT count(*), coalesce(sum(CASE
  WHEN last_ts>first_ts THEN 1
  WHEN last_ts=first_ts THEN
    (SELECT max(id) FROM events
      WHERE project_id=?1 AND name_id=?3 AND person_id=x.person_id AND ts=x.last_ts) >
    (SELECT min(id) FROM events
      WHERE project_id=?1 AND name_id=?2 AND person_id=x.person_id AND ts=x.first_ts)
  ELSE 0 END),0)
FROM extrema x;

-- funnel_names
SELECT coalesce((SELECT id FROM event_names WHERE project_id=?1 AND name=?2),0),
       coalesce((SELECT id FROM event_names WHERE project_id=?1 AND name=?3),0);

-- funnel_stream
SELECT person_id,ts,id FROM events INDEXED BY events_funnel
WHERE project_id=?1 AND name_id=?2 AND ts BETWEEN ?3 AND ?4
ORDER BY person_id,ts,id;
