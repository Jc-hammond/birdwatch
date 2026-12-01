//go:build birdwatch_c3

package server

import (
	"database/sql"
	"strings"
	"time"
)

var c3OverviewSQL = c3Statements("overview")
var c3TopFull = strings.Replace(c3OverviewSQL["top"], "{{partial}}", "", 1)
var c3TopPartial = strings.Replace(c3OverviewSQL["top"], "{{partial}}",
	"UNION ALL SELECT name_id,n FROM ("+c3OverviewSQL["partial_names"]+")", 1)

type c3DayTotals struct{ events, visitors, views int64 }

func (q c3Report) hasLater(end time.Time) (bool, error) {
	var later bool
	err := q.db.QueryRow(c3OverviewSQL["has_later"], q.project, end.UnixMicro(), (c3Day(end)+1)*c3DayMicros).Scan(&later)
	return later, err
}

func (q c3Report) overview(days int) (any, error) {
	out := record{"as_of": q.end.Format(stamp)}
	for i, key := range []string{"current", "previous"} {
		start, end := q.start.AddDate(0, 0, -i*days), q.end.AddDate(0, 0, -i*days)
		startDay, endDay := c3Day(start), c3Day(end)
		lastFullDay := endDay
		partial, err := q.hasLater(end)
		if err != nil {
			return nil, err
		}
		if partial {
			lastFullDay--
		}

		series := make([]c3DayTotals, days)
		totals, err := records(q.db, c3OverviewSQL["daily"], q.project, startDay, lastFullDay)
		if err != nil {
			return nil, err
		}
		for _, r := range totals {
			d := r["day"].(int64) - startDay
			series[d].events, series[d].views = r["n"].(int64), r["pages"].(int64)
		}
		people, err := records(q.db, c3OverviewSQL["daily_exact"], q.project, startDay, lastFullDay)
		if err != nil {
			return nil, err
		}
		var unique int64
		for _, r := range people {
			series[r["day"].(int64)-startDay].visitors = r["people"].(int64)
			if n, ok := r["new_people"].(int64); ok {
				unique += n
			}
		}

		var cutoff []any
		if partial {
			last := &series[days-1]
			var newlySeen int64
			midnight := endDay * c3DayMicros
			if err := q.db.QueryRow(c3OverviewSQL["partial_exact"], q.project, endDay, end.UnixMicro()-midnight, startDay).
				Scan(&last.visitors, &newlySeen); err != nil {
				return nil, err
			}
			unique += newlySeen
			cutoff = []any{sql.Named("cutoff_start", midnight), sql.Named("cutoff_end", end.UnixMicro())}
			boundary, err := records(q.db, c3OverviewSQL["partial_names"], append([]any{sql.Named("project", q.project)}, cutoff...)...)
			if err != nil {
				return nil, err
			}
			for _, r := range boundary {
				n := r["n"].(int64)
				last.events += n
				if r["name"] == "page_view" || r["name"] == "$pageview" {
					last.views += n
				}
			}
		}

		var events, views int64
		for _, d := range series {
			events += d.events
			views += d.views
		}
		out[key] = metrics(events, unique, views)
		if i == 0 {
			points := make([]record, 0, days)
			for day, d := range series {
				date := start.AddDate(0, 0, day).Format(time.DateOnly)
				points = append(points, record{"date": date, "values": metrics(d.events, d.visitors, d.views)})
			}
			out["series"] = points
			query := c3TopFull
			if partial {
				query = c3TopPartial
			}
			args := []any{sql.Named("project", q.project), sql.Named("first_day", startDay), sql.Named("last_day", lastFullDay)}
			top, err := records(q.db, query, append(args, cutoff...)...)
			if err != nil {
				return nil, err
			}
			out["top"] = top
		}
	}

	recent, err := q.events(nil, nil, 5)
	if err != nil {
		return nil, err
	}
	c3Times(recent, "timestamp")
	out["recent"] = recent
	return out, nil
}
