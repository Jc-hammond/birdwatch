//go:build birdwatch_c3

package storage

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"os"

	"github.com/ncruces/go-sqlite3"
)

//go:embed c3_schema.sql
var c3Schema string

func (s *Store) configureC3(ctx context.Context) error {
	if _, err := s.writer.ExecContext(ctx, "PRAGMA cache_size=-65536"); err != nil {
		return err
	}
	if _, err := s.readers.ExecContext(ctx, "PRAGMA cache_size=-8192"); err != nil {
		return err
	}
	var version string
	var synchronous, writeCache, readCache, mmap int
	for _, setting := range []struct {
		db    *sql.DB
		query string
		out   any
	}{
		{s.writer, "SELECT sqlite_version()", &version},
		{s.writer, "PRAGMA synchronous", &synchronous},
		{s.writer, "PRAGMA cache_size", &writeCache},
		{s.readers, "PRAGMA cache_size", &readCache},
		{s.readers, "PRAGMA mmap_size", &mmap},
	} {
		if err := setting.db.QueryRowContext(ctx, setting.query).Scan(setting.out); err != nil {
			return err
		}
	}
	if path := os.Getenv("C3_META"); path != "" {
		return os.WriteFile(path, fmt.Appendf(nil,
			"{\"sqlite\":%q,\"synchronous\":%d,\"write_cache\":%d,\"read_cache\":%d,\"mmap\":%d}\n",
			version, synchronous, writeCache, readCache, mmap), 0600)
	}
	return nil
}

// C3NativeRead uses native integer column readers on the existing read-only pool.
func (s *Store) C3NativeRead(ctx context.Context, work func(*sqlite3.Conn) error) error {
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	conn, err := s.readers.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	err = conn.Raw(func(raw any) (err error) {
		db := raw.(interface{ Raw() *sqlite3.Conn }).Raw()
		defer db.SetInterrupt(db.SetInterrupt(ctx))
		tx := db.Begin()
		defer func() { err = errors.Join(err, tx.Rollback()) }()
		return work(db)
	})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}
