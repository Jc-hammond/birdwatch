//go:build birdwatch_c3

package main

import (
	"context"
	"errors"
)

func c3VisitorCount(events int) int { return max(1, events/10) }

type c3ReportResult struct {
	Current            []float64
	Total              *int
	Entered, Converted int64
}

func (p *c3ReportResult) decodeFor(report string) any {
	switch report {
	case "overview", "events", "people", "funnel":
		return p
	default:
		return nil
	}
}

func (p c3ReportResult) verify(ctx context.Context, url, report string, r result, lastSample bool) error {
	switch report {
	case "overview":
		if len(p.Current) < 2 || p.Current[0] != float64(r.Events) || p.Current[1] != float64(r.Visitors) {
			return errors.New("overview event or visitor count differs from the 30-day fixture")
		}
	case "events", "people":
		want := r.Events
		if report == "people" {
			want = r.Visitors
		}
		if p.Total == nil || *p.Total != want {
			return errors.New("list total differs from the 30-day fixture")
		}
	case "funnel":
		if lastSample {
			var reference c3ReportResult
			if err := request(ctx, "GET", url+"&c3_seek=1", nil, 200, &reference); err != nil {
				return err
			}
			if p.Entered != reference.Entered || p.Converted != reference.Converted {
				return errors.New("the merged and seek-based funnel counts disagree")
			}
		}
	}
	return nil
}
