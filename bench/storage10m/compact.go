//go:build ignore

package storage

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"strings"
)

//go:embed c3schema.sql
var c3Schema string

func openC3(ctx context.Context, path string, existing bool) (*Store, error) {
	writer, err := sql.Open(C3_DRIVER, c3URI(path, "rw"))
	if err != nil {
		return nil, err
	}
	writer.SetMaxOpenConns(1)
	readers, err := sql.Open(C3_DRIVER, c3URI(path, "ro"))
	if err != nil {
		writer.Close()
		return nil, err
	}
	readers.SetMaxOpenConns(1)
	s := &Store{path: path, writer: writer, readers: readers}
	if !existing {
		schema := c3Schema
		if C3_LAYOUT == "minimal" {
			schema, _, _ = strings.Cut(schema, "\n-- indexed\n")
		}
		_, err = writer.ExecContext(ctx, schema)
	}
	if err == nil {
		var journal string
		err = writer.QueryRowContext(ctx, "PRAGMA journal_mode=WAL").Scan(&journal)
		if err == nil && journal != "wal" {
			err = fmt.Errorf("journal mode %q", journal)
		}
	}
	if err == nil {
		err = c3Settings(ctx, writer, readers)
	}
	if err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}
