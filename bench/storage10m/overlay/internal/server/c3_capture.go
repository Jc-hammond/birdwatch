//go:build birdwatch_c3

package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"
)

var c3CaptureSQL = c3Statements("capture")
var c3CaptureUpdates = strings.Split(c3CaptureSQL["apply"], ";")

type c3Batch struct {
	seen map[string]bool
	rows [][]any
}

func (b *c3Batch) add(name, person string, ts time.Time, properties string, uuid *string) {
	if uuid != nil {
		b.seen[*uuid] = true
	}
	b.rows = append(b.rows, []any{name, person, ts.UnixMicro(), c3Day(ts), json.RawMessage(properties), uuid})
}

func (b *c3Batch) write(ctx context.Context, tx *sql.Tx, project int64) error {
	if len(b.rows) == 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, c3CaptureSQL["reset"]); err != nil {
		return err
	}
	data, err := json.Marshal(b.rows)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, c3CaptureSQL["stage"], string(data)); err != nil {
		return err
	}
	for _, query := range c3CaptureUpdates {
		if _, err := tx.ExecContext(ctx, query, project); err != nil {
			return err
		}
	}
	return nil
}
