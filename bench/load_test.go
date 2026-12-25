package main

import (
	"context"
	"database/sql"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/Jc-hammond/birdwatch/internal/storage"
)

func TestRepeatableEvents(t *testing.T) {
	const count = 237
	anchor := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	var first []event
	for offset := 0; offset < count; offset += batchSize {
		first = append(first, batch(offset, count, anchor)...)
	}
	// Concurrent clients can request batches in a different order on the next run.
	second := make([]event, count)
	for offset := (count - 1) / batchSize * batchSize; offset >= 0; offset -= batchSize {
		copy(second[offset:], batch(offset, count, anchor))
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatal("event data changes with worker order")
	}
}

func TestBulkSeedMatchesTriggers(t *testing.T) {
	ctx := context.Background()
	anchor := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	const total = 450
	bulkCount := bulkSplit(total)
	if bulkCount <= 0 || bulkCount >= total || bulkCount%batchSize != 0 {
		t.Fatalf("unexpected bulk split %d for %d events", bulkCount, total)
	}

	dir := t.TempDir()
	bulkPath := filepath.Join(dir, "bulk.sqlite3")
	trigPath := filepath.Join(dir, "triggers.sqlite3")

	openProject := func(path string) int64 {
		t.Helper()
		s, err := storage.Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		id, err := s.CreateProject(ctx, "Benchmark")
		if err != nil {
			s.Close()
			t.Fatal(err)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		return id
	}

	bulkProject := openProject(bulkPath)
	trigProject := openProject(trigPath)
	if bulkProject != trigProject {
		t.Fatalf("project IDs differ: %d vs %d", bulkProject, trigProject)
	}

	if err := bulkSeed(ctx, bulkPath, bulkProject, bulkCount, total, anchor); err != nil {
		t.Fatal(err)
	}

	insertTail := func(path string, from int) {
		t.Helper()
		db, err := sql.Open("sqlite3", sqliteURI(path))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		for first := from; first < total; first += batchSize {
			for i, row := range batch(first, total, anchor) {
				props := `{"screen":` + strconv.Itoa(row.Properties["screen"]) + `}`
				if _, err := tx.ExecContext(ctx,
					`INSERT INTO events(id,project_id,event,distinct_id,timestamp,properties,uuid) VALUES(?,?,?,?,?,?,NULL)`,
					int64(first+i+1), trigProject, row.Name, row.Person, row.Timestamp.UTC().Format(storage.TimestampLayout), props,
				); err != nil {
					t.Fatal(err)
				}
			}
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}

	// Replay the tail onto the bulk-seeded DB (verifying triggers were restored)
	// and insert all events through triggers onto the reference DB.
	insertTail(bulkPath, bulkCount)
	insertTail(trigPath, 0)

	dump := func(path, query string) [][]string {
		t.Helper()
		db, err := sql.Open("sqlite3", sqliteURI(path))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		rows, err := db.QueryContext(ctx, query)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		cols, err := rows.Columns()
		if err != nil {
			t.Fatal(err)
		}
		var out [][]string
		for rows.Next() {
			raw := make([]sql.NullString, len(cols))
			dest := make([]any, len(cols))
			for i := range dest {
				dest[i] = &raw[i]
			}
			if err := rows.Scan(dest...); err != nil {
				t.Fatal(err)
			}
			row := make([]string, len(cols))
			for i, v := range raw {
				if v.Valid {
					row[i] = v.String
				} else {
					row[i] = "<NULL>"
				}
			}
			out = append(out, row)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return out
	}

	queries := map[string]string{
		"events":       "SELECT id,project_id,event,distinct_id,timestamp,properties,uuid FROM events ORDER BY id",
		"daily_events": "SELECT project_id,day,event,count FROM daily_events ORDER BY project_id,day,event",
		"daily_people": "SELECT project_id,day,distinct_id,count,first_ts,last_ts,previous_day FROM daily_people ORDER BY project_id,distinct_id,day",
		"schema":       "SELECT type,name,sql FROM sqlite_master WHERE type IN ('index','trigger') AND sql IS NOT NULL ORDER BY type,name",
	}
	for name, query := range queries {
		got := dump(bulkPath, query)
		want := dump(trigPath, query)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s differs between bulk seed (%d rows) and trigger-maintained ingest (%d rows)", name, len(got), len(want))
		}
	}
}
