//go:build ignore

package storage

import (
	"context"
	"errors"

	"github.com/ncruces/go-sqlite3"
)

// C3NativeRead benchmarks the driver's integer column readers on the same
// read-only pool as the other reports.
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
