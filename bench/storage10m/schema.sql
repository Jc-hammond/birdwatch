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
