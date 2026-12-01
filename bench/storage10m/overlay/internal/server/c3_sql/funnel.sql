-- name: names
SELECT coalesce((SELECT id FROM event_names WHERE project_id=?1 AND name=?2),0),
       coalesce((SELECT id FROM event_names WHERE project_id=?1 AND name=?3),0);

-- name: stream
SELECT person_id,ts,id FROM events INDEXED BY events_funnel
WHERE project_id=?1 AND name_id=?2 AND ts BETWEEN ?3 AND ?4
ORDER BY person_id,ts,id;

-- name: reference
WITH starts AS (
  SELECT person_id, min(ts) AS ts FROM events INDEXED BY events_funnel
  WHERE project_id=?1 AND name_id=?2 AND ts BETWEEN ?4 AND ?5 GROUP BY person_id
)
SELECT count(*), coalesce(sum(EXISTS (
  SELECT 1 FROM events e INDEXED BY events_funnel
  WHERE e.project_id=?1 AND e.name_id=?3 AND e.person_id=s.person_id AND e.ts BETWEEN s.ts AND ?5
    AND (e.ts>s.ts OR e.id>(
      SELECT min(a.id) FROM events a INDEXED BY events_funnel
      WHERE a.project_id=?1 AND a.name_id=?2 AND a.person_id=s.person_id AND a.ts=s.ts
    ))
)),0)
FROM starts s;
