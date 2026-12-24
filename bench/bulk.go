package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Jc-hammond/birdwatch/internal/storage"
	_ "github.com/ncruces/go-sqlite3/driver"
)

const bulkLiveTail = 1000

// bulkSplit returns the batch-aligned prefix to bulk-load before switching to
// live HTTP capture for the remaining tail.
func bulkSplit(count int) int {
	if count <= batchSize {
		return 0
	}
	tail := min(bulkLiveTail, (count/10/batchSize)*batchSize)
	if tail < batchSize {
		tail = batchSize
	}
	bulkCount := ((count - tail) / batchSize) * batchSize
	if bulkCount < 0 {
		return 0
	}
	return bulkCount
}

func sqliteURI(path string) string {
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	u := url.URL{Scheme: "file", Path: path}
	q := url.Values{"mode": {"rw"}}
	q.Add("_pragma", "busy_timeout(5000)")
	u.RawQuery = q.Encode()
	return u.String()
}

type schemaObject struct {
	name string
	sql  string
}

func quoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func querySchemaObjects(ctx context.Context, db *sql.DB, query string) ([]schemaObject, error) {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var objects []schemaObject
	for rows.Next() {
		var obj schemaObject
		if err := rows.Scan(&obj.name, &obj.sql); err != nil {
			return nil, err
		}
		objects = append(objects, obj)
	}
	return objects, rows.Err()
}

// bulkSeed populates the first bulkCount events of a totalCount dataset directly
// into SQLite with indexes and triggers temporarily suspended, then rebuilds
// rollups, indexes, and triggers so the resulting database matches HTTP ingest.
func bulkSeed(ctx context.Context, dbPath string, projectID int64, bulkCount, totalCount int, anchor time.Time) (err error) {
	if bulkCount <= 0 {
		return nil
	}
	abs, err := filepath.Abs(dbPath)
	if err != nil {
		return err
	}
	db, err := sql.Open("sqlite3", sqliteURI(abs))
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := db.Close(); err == nil {
			err = closeErr
		}
	}()
	db.SetMaxOpenConns(1)

	for _, pragma := range []string{
		"PRAGMA foreign_keys = OFF",
		"PRAGMA synchronous = OFF",
		"PRAGMA journal_mode = OFF",
		"PRAGMA temp_store = FILE",
		"PRAGMA cache_size = -16384",
	} {
		if _, err = db.ExecContext(ctx, pragma); err != nil {
			return err
		}
	}

	triggers, err := querySchemaObjects(ctx, db, `SELECT name, sql FROM sqlite_master WHERE type='trigger' AND sql IS NOT NULL ORDER BY name`)
	if err != nil {
		return err
	}
	indexes, err := querySchemaObjects(ctx, db, `SELECT name, sql FROM sqlite_master WHERE type='index' AND sql IS NOT NULL AND tbl_name IN ('events','daily_events','daily_people') ORDER BY name`)
	if err != nil {
		return err
	}
	var rollupTables int
	if err = db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type='table' AND name IN ('daily_events','daily_people')`).Scan(&rollupTables); err != nil {
		return err
	}

	for _, tr := range triggers {
		if _, err = db.ExecContext(ctx, "DROP TRIGGER IF EXISTS "+quoteIdent(tr.name)); err != nil {
			return err
		}
	}
	for _, idx := range indexes {
		if _, err = db.ExecContext(ctx, "DROP INDEX IF EXISTS "+quoteIdent(idx.name)); err != nil {
			return err
		}
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, `INSERT INTO events(id,project_id,event,distinct_id,timestamp,properties,uuid) VALUES(?,?,?,?,?,?,NULL)`)
	if err != nil {
		return err
	}
	for first := 0; first < bulkCount; first += batchSize {
		if err = ctx.Err(); err != nil {
			stmt.Close()
			return err
		}
		rows := batch(first, totalCount, anchor)
		limit := min(len(rows), bulkCount-first)
		for i := range limit {
			row := rows[i]
			props := `{"screen":` + strconv.Itoa(row.Properties["screen"]) + `}`
			if _, err = stmt.ExecContext(ctx, int64(first+i+1), projectID, row.Name, row.Person, row.Timestamp.UTC().Format(storage.TimestampLayout), props); err != nil {
				stmt.Close()
				return err
			}
		}
	}
	if err = stmt.Close(); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}

	if rollupTables == 2 {
		if _, err = db.ExecContext(ctx, `INSERT INTO daily_events SELECT project_id,substr(timestamp,1,10),event,count(*) FROM events GROUP BY 1,2,3`); err != nil {
			return err
		}
		if _, err = db.ExecContext(ctx, `INSERT INTO daily_people SELECT project_id,day,distinct_id,n,first_ts,last_ts,
 lag(day,1,'') OVER(PARTITION BY project_id,distinct_id ORDER BY day)
 FROM (SELECT project_id,substr(timestamp,1,10) day,distinct_id,count(*) n,min(timestamp) first_ts,max(timestamp) last_ts
 FROM events GROUP BY 1,2,3)`); err != nil {
			return err
		}
	}

	for _, idx := range indexes {
		if _, err = db.ExecContext(ctx, idx.sql); err != nil {
			return fmt.Errorf("recreate index %s: %w", idx.name, err)
		}
	}
	for _, tr := range triggers {
		if _, err = db.ExecContext(ctx, tr.sql); err != nil {
			return fmt.Errorf("recreate trigger %s: %w", tr.name, err)
		}
	}

	var journal string
	if err = db.QueryRowContext(ctx, "PRAGMA journal_mode = WAL").Scan(&journal); err != nil {
		return err
	}
	if journal != "wal" {
		return errors.New("SQLite could not restore WAL mode after bulk seed")
	}
	for _, pragma := range []string{
		"PRAGMA synchronous = FULL",
		"PRAGMA foreign_keys = ON",
	} {
		if _, err = db.ExecContext(ctx, pragma); err != nil {
			return err
		}
	}
	return nil
}
