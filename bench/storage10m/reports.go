//go:build ignore

package server

import (
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Jc-hammond/birdwatch/internal/storage"
)

//go:embed c3reports.sql
var c3Reports string

var c3Queries = c3Statements(c3Reports)

const c3DayMicros int64 = 86400000000

type c3Report struct {
	db         storage.Reader
	project    int64
	start, end time.Time
}

func c3Day(t time.Time) int64 { return t.UTC().Truncate(24*time.Hour).UnixMicro() / c3DayMicros }

func (s *Server) c3Report(kind string) endpoint {
	return func(r *http.Request) (any, error) {
		project, _ := strconv.ParseInt(r.PathValue("project"), 10, 64)
		params := r.URL.Query()
		days := 7
		if value := params.Get("days"); value != "" {
			var err error
			days, err = strconv.Atoi(value)
			if err != nil || (days != 1 && days != 7 && days != 14 && days != 30) {
				return nil, badParam("days")
			}
		}
		var result any
		err := s.db.Read(r.Context(), func(db storage.Reader) error {
			p, err := records(db, "SELECT id,name,created_at,write_key,sample_as_of FROM projects WHERE id=?", project)
			if err != nil {
				return err
			}
			if len(p) == 0 {
				return failure{404, "not_found", "Project not found."}
			}
			end := time.Now().UTC()
			if historical, ok := p[0]["sample_as_of"].(string); ok {
				end, err = time.Parse(stamp, historical)
				if err != nil {
					return err
				}
			}
			q := c3Report{db, project, end.Truncate(24*time.Hour).AddDate(0, 0, 1-days), end}
			switch kind {
			case "setup":
				result = p[0]
			case "overview":
				result, err = q.overview(days)
			case "funnel":
				result, err = q.funnel(params.Get("first"), params.Get("second"), params.Get("c3_group") == "1")
			case "events", "people":
				result, err = q.list(kind, params.Get("name"), params.Get("person"), params.Get("q"), params.Get("cursor"), params.Get("include_total") == "1")
			case "names":
				rows, e := records(db, c3Queries["names"], project)
				names := make([]any, 0, len(rows))
				for _, row := range rows {
					names = append(names, row["name"])
				}
				result, err = record{"names": names}, e
			}
			return err
		})
		return result, err
	}
}

func c3SQL(name string, blocks ...string) string {
	return strings.NewReplacer(blocks...).Replace(c3Queries[name])
}

func c3Times(rows []record, fields ...string) {
	for _, r := range rows {
		for _, field := range fields {
			r[field] = time.UnixMicro(r[field].(int64)).UTC().Format(stamp)
		}
	}
}

type c3Cursor struct {
	Time   int64
	ID     int64
	Person string
}

func (q c3Report) list(kind, name, person, search, raw string, total bool) (any, error) {
	out := record{"as_of": q.end.Format(stamp), "next": nil}
	var cursor c3Cursor
	if raw != "" {
		b, err := base64.RawURLEncoding.DecodeString(raw)
		if err != nil || json.Unmarshal(b, &cursor) != nil {
			return nil, badParam("cursor")
		}
	}
	var rows []record
	var err error
	if kind == "events" {
		var args []any
		var filters strings.Builder
		args = append(args, q.project, q.start.UnixMicro(), q.end.UnixMicro())
		index := ""
		if name != "" {
			filters.WriteString(" AND e.name_id=(SELECT id FROM event_names WHERE project_id=?1 AND name=?)")
			args = append(args, name)
		}
		if person != "" {
			index = "INDEXED BY events_person"
			filters.WriteString(" AND e.person_id=(SELECT id FROM people WHERE project_id=?1 AND distinct_id=?)")
			args = append(args, person)
		}
		if search != "" {
			filters.WriteString(" AND (instr(lower(n.name),lower(?))>0 OR instr(lower(p.distinct_id),lower(?))>0)")
			args = append(args, search, search)
		}
		if raw != "" {
			filters.WriteString(" AND (e.ts,e.id)<(?,?)")
			args = append(args, cursor.Time, cursor.ID)
		}
		rows, err = records(q.db, c3SQL("events", "{{index}}", index, "{{filters}}", filters.String(), "{{limit}}", "31"), args...)
		if err != nil {
			return nil, err
		}
		if len(rows) > 30 {
			cursor = c3Cursor{Time: rows[29]["timestamp"].(int64), ID: rows[29]["id"].(int64)}
		}
		c3Times(rows, "timestamp")
		if total && raw == "" && name == "" && person == "" && search == "" {
			var partial bool
			if err = q.db.QueryRow(c3Queries["has_later"], q.project, q.end.UnixMicro(), (c3Day(q.end)+1)*c3DayMicros).Scan(&partial); err != nil {
				return nil, err
			}
			if !partial {
				var n int64
				err = q.db.QueryRow(c3Queries["event_total"], q.project, c3Day(q.start), c3Day(q.end)).Scan(&n)
				out["total"] = n
			}
		}
	} else {
		args := []any{q.project}
		filter := ""
		if raw != "" {
			filter = " AND (last_ts,distinct_id)<(?,?)"
			args = append(args, cursor.Time, cursor.Person)
		}
		rows, err = records(q.db, c3SQL("people", "{{filters}}", filter), args...)
		if err != nil {
			return nil, err
		}
		if len(rows) > 30 {
			cursor = c3Cursor{Time: rows[29]["last_seen"].(int64), Person: rows[29]["distinct_id"].(string)}
		}
		c3Times(rows, "first_seen", "last_seen")
		if total && raw == "" {
			var n int64
			err = q.db.QueryRow(c3Queries["people_total"], q.project).Scan(&n)
			out["total"] = n
		}
	}
	if len(rows) > 30 {
		b, _ := json.Marshal(cursor)
		out["next"] = base64.RawURLEncoding.EncodeToString(b)
		rows = rows[:30]
	}
	out["rows"] = rows
	return out, err
}

func (q c3Report) funnel(first, second string, grouped bool) (any, error) {
	var firstID, secondID int64
	if err := q.db.QueryRow(`SELECT
		coalesce((SELECT id FROM event_names WHERE project_id=?1 AND name=?2),0),
		coalesce((SELECT id FROM event_names WHERE project_id=?1 AND name=?3),0)`, q.project, first, second).Scan(&firstID, &secondID); err != nil {
		return nil, err
	}
	firstIndex, nextIndex := "events_time", "events_person"
	if C3_INDEXED {
		firstIndex, nextIndex = "events_funnel", "events_funnel"
	}
	var entered, converted int64
	query := c3SQL("funnel", "{{first_index}}", firstIndex, "{{next_index}}", nextIndex)
	if grouped {
		query = c3Queries["funnel_grouped"]
	}
	err := q.db.QueryRow(query, q.project, firstID, secondID, q.start.UnixMicro(), q.end.UnixMicro()).Scan(&entered, &converted)
	return record{"entered": entered, "converted": converted}, err
}

func (q c3Report) overview(days int) (any, error) {
	out := record{"as_of": q.end.Format(stamp)}
	for i, key := range []string{"current", "previous"} {
		start, end := q.start.AddDate(0, 0, -i*days), q.end.AddDate(0, 0, -i*days)
		startDay, endDay := c3Day(start), c3Day(end)
		lastDay := endDay
		var partial bool
		if err := q.db.QueryRow(c3Queries["has_later"], q.project, end.UnixMicro(), (endDay+1)*c3DayMicros).Scan(&partial); err != nil {
			return nil, err
		}
		if partial {
			lastDay--
		}
		rows, err := records(q.db, c3Queries["daily"], q.project, startDay, lastDay)
		if err != nil {
			return nil, err
		}
		type numbers struct{ n, people, pages int64 }
		series := make(map[int64]numbers, days)
		for _, r := range rows {
			series[r["day"].(int64)] = numbers{n: r["n"].(int64), pages: r["pages"].(int64)}
		}
		var unique int64
		if C3_INDEXED {
			people, err := records(q.db, c3Queries["daily_exact"], q.project, startDay, lastDay)
			if err != nil {
				return nil, err
			}
			for _, r := range people {
				d := r["day"].(int64)
				v := series[d]
				v.people = r["people"].(int64)
				series[d] = v
				if n, ok := r["new_people"].(int64); ok {
					unique += n
				}
			}
			if partial {
				var total, newPeople int64
				if err = q.db.QueryRow(c3Queries["partial_exact"], q.project, endDay*c3DayMicros, end.UnixMicro(), startDay, endDay).
					Scan(&total, &newPeople); err != nil {
					return nil, err
				}
				series[endDay] = numbers{people: total}
				unique += newPeople
			}
		} else {
			if i == 0 {
				people, err := records(q.db, c3Queries["daily_scan"], q.project, start.UnixMicro(), end.UnixMicro())
				if err != nil {
					return nil, err
				}
				for _, r := range people {
					d := r["day"].(int64)
					v := series[d]
					v.people = r["people"].(int64)
					series[d] = v
				}
			}
			if err = q.db.QueryRow(c3Queries["unique_scan"], q.project, start.UnixMicro(), end.UnixMicro()).Scan(&unique); err != nil {
				return nil, err
			}
		}
		var topPartial string
		var args = []any{q.project, startDay, lastDay}
		if partial {
			boundary, err := records(q.db, c3Queries["partial_names"], q.project, endDay*c3DayMicros, end.UnixMicro())
			if err != nil {
				return nil, err
			}
			v := series[endDay]
			for _, r := range boundary {
				v.n += r["n"].(int64)
			}
			if err = q.db.QueryRow(`SELECT count(*) FROM events e JOIN event_names n ON n.id=e.name_id
				WHERE e.project_id=?1 AND e.ts BETWEEN ?2 AND ?3 AND n.name IN ('page_view','$pageview')`,
				q.project, endDay*c3DayMicros, end.UnixMicro()).Scan(&v.pages); err != nil {
				return nil, err
			}
			series[endDay] = v
			topPartial = " UNION ALL " + strings.NewReplacer("?2", "?4", "?3", "?5").Replace(c3Queries["partial_names"])
			topPartial = strings.TrimSuffix(topPartial, ";")
			args = append(args, endDay*c3DayMicros, end.UnixMicro())
		}
		points := make([]record, 0, days)
		var total, pages int64
		for d := startDay; d <= endDay; d++ {
			v := series[d]
			total += v.n
			pages += v.pages
			points = append(points, record{"date": time.UnixMicro(d * c3DayMicros).UTC().Format(time.DateOnly), "values": metrics(v.n, v.people, v.pages)})
		}
		out[key] = metrics(total, unique, pages)
		if i == 0 {
			out["series"] = points
			top, err := records(q.db, c3SQL("top", "{{partial}}", topPartial), args...)
			if err != nil {
				return nil, err
			}
			out["top"] = top
		}
	}
	recent, err := records(q.db, c3SQL("events", "{{index}}", "", "{{filters}}", "", "{{limit}}", "5"), q.project, q.start.UnixMicro(), q.end.UnixMicro())
	if err != nil {
		return nil, err
	}
	c3Times(recent, "timestamp")
	out["recent"] = recent
	return out, nil
}
