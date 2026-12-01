//go:build birdwatch_c3

package server

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Jc-hammond/birdwatch/internal/storage"
)

var c3ListSQL = c3Statements("lists")

const c3DayMicros int64 = 86400000000
const c3PageSize = 30

type c3Report struct {
	db         storage.Reader
	project    int64
	start, end time.Time
}

func c3Day(t time.Time) int64 { return t.UTC().Truncate(24*time.Hour).UnixMicro() / c3DayMicros }

func c3Start(end time.Time, days int) time.Time {
	return end.Truncate(24*time.Hour).AddDate(0, 0, 1-days)
}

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
		if kind == "funnel" && params.Get("c3_seek") != "1" {
			return s.c3Funnel(r.Context(), project, days, params.Get("first"), params.Get("second"))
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
			q := c3Report{db, project, c3Start(end, days), end}
			switch kind {
			case "setup":
				result = p[0]
			case "overview":
				result, err = q.overview(days)
			case "funnel":
				result, err = q.referenceFunnel(params.Get("first"), params.Get("second"))
			case "events", "people":
				result, err = q.list(kind, params)
			case "names":
				rows, e := records(db, c3ListSQL["names"], project)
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

func (q c3Report) events(params url.Values, cursor *c3Cursor, limit int) ([]record, error) {
	args := []any{q.project, q.start.UnixMicro(), q.end.UnixMicro()}
	var filters []string
	index := ""
	if name := params.Get("name"); name != "" {
		filters = append(filters, c3ListSQL["by_name"])
		args = append(args, name)
	}
	if person := params.Get("person"); person != "" {
		index = c3ListSQL["by_person_index"]
		filters = append(filters, c3ListSQL["by_person"])
		args = append(args, person)
	}
	if search := params.Get("q"); search != "" {
		filters = append(filters, c3ListSQL["search"])
		args = append(args, search, search)
	}
	if cursor != nil {
		filters = append(filters, c3ListSQL["event_cursor"])
		args = append(args, cursor.Time, cursor.ID)
	}
	query := strings.NewReplacer("{{index}}", index, "{{filters}}", strings.Join(filters, " ")).Replace(c3ListSQL["events"])
	return records(q.db, query, append(args, limit)...)
}

func (q c3Report) list(kind string, params url.Values) (any, error) {
	var after *c3Cursor
	if raw := params.Get("cursor"); raw != "" {
		after = new(c3Cursor)
		b, err := base64.RawURLEncoding.DecodeString(raw)
		if err != nil || json.Unmarshal(b, after) != nil {
			return nil, badParam("cursor")
		}
	}
	out := record{"as_of": q.end.Format(stamp), "next": nil}
	withTotal := after == nil && params.Get("include_total") == "1"
	var rows []record
	var next c3Cursor
	var err error
	if kind == "events" {
		rows, err = q.events(params, after, c3PageSize+1)
		if err != nil {
			return nil, err
		}
		if len(rows) > c3PageSize {
			last := rows[c3PageSize-1]
			next = c3Cursor{Time: last["timestamp"].(int64), ID: last["id"].(int64)}
		}
		c3Times(rows, "timestamp")
		if withTotal && params.Get("name") == "" && params.Get("person") == "" && params.Get("q") == "" {
			partial, err := q.hasLater(q.end)
			if err != nil {
				return nil, err
			}
			if !partial {
				var n int64
				if err := q.db.QueryRow(c3ListSQL["event_total"], q.project, c3Day(q.start), c3Day(q.end)).Scan(&n); err != nil {
					return nil, err
				}
				out["total"] = n
			}
		}
	} else {
		args := []any{q.project}
		filter := ""
		if after != nil {
			filter = c3ListSQL["people_cursor"]
			args = append(args, after.Time, after.Person)
		}
		rows, err = records(q.db, strings.Replace(c3ListSQL["people"], "{{filters}}", filter, 1), args...)
		if err != nil {
			return nil, err
		}
		if len(rows) > c3PageSize {
			last := rows[c3PageSize-1]
			next = c3Cursor{Time: last["last_seen"].(int64), Person: last["distinct_id"].(string)}
		}
		c3Times(rows, "first_seen", "last_seen")
		if withTotal {
			var n int64
			if err := q.db.QueryRow(c3ListSQL["people_total"], q.project).Scan(&n); err != nil {
				return nil, err
			}
			out["total"] = n
		}
	}
	if len(rows) > c3PageSize {
		b, _ := json.Marshal(next)
		out["next"] = base64.RawURLEncoding.EncodeToString(b)
		rows = rows[:c3PageSize]
	}
	out["rows"] = rows
	return out, nil
}
