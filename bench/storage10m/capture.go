//go:build ignore

package server

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed c3write.sql
var c3Write string

func c3Statements(doc string) map[string]string {
	queries := make(map[string]string)
	for _, item := range strings.Split("\n"+doc, "\n-- ")[1:] {
		name, stmt, _ := strings.Cut(item, "\n")
		queries[name] = strings.TrimSpace(stmt)
	}
	return queries
}

type c3Batch struct {
	uuid map[string]bool
	rows [][]any
}

func (b *c3Batch) add(name, person string, ts, day int64, props string, uuid any) {
	if uuid != nil {
		b.uuid[uuid.(string)] = true
	}
	b.rows = append(b.rows, []any{name, person, ts, day, json.RawMessage(props), uuid})
}

var c3Writes = c3Statements(c3Write)

func (b *c3Batch) write(ctx context.Context, tx *sql.Tx, project int64) error {
	if len(b.rows) == 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, c3Writes["incoming"]); err != nil {
		return err
	}
	data, err := json.Marshal(b.rows)
	if err != nil {
		return err
	}
	for _, stmt := range strings.Split(strings.TrimSuffix(c3Writes["batch"], ";"), ";") {
		var args []any
		switch {
		case strings.Contains(stmt, "?2"):
			args = []any{project, string(data)}
		case strings.Contains(stmt, "?1"):
			args = []any{project}
		}
		if _, err := tx.ExecContext(ctx, stmt, args...); err != nil {
			return err
		}
	}
	if C3_INDEXED {
		_, err = tx.ExecContext(ctx, c3Writes["activity"], project)
	}
	return err
}
