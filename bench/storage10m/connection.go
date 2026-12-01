//go:build ignore

package storage

import (
	"context"
	"database/sql"
	"fmt"
	"os"
)

// C3 only. All driver installation and instrumentation happen in a scratch tree.
func c3URI(path, mode string) string {
	uri := fileURI(path, mode)
	if C3_DRIVER == "sqlite3" && C3_MATTN && mode == "rw" {
		uri += "&_foreign_keys=on&_busy_timeout=5000&_synchronous=FULL"
	}
	return uri
}

func c3Settings(ctx context.Context, writer, readers *sql.DB) error {
	if C3_SETTINGS != "default" {
		if _, err := writer.ExecContext(ctx, "PRAGMA cache_size=-65536"); err != nil {
			return err
		}
		if _, err := readers.ExecContext(ctx, "PRAGMA cache_size=-8192"); err != nil {
			return err
		}
	}
	if C3_SETTINGS == "mmap" || C3_SETTINGS == "normal" {
		if _, err := readers.ExecContext(ctx, "PRAGMA mmap_size=268435456"); err != nil {
			return err
		}
	}
	if C3_SETTINGS == "normal" {
		if _, err := writer.ExecContext(ctx, "PRAGMA synchronous=NORMAL"); err != nil {
			return err
		}
	}

	var version string
	var synchronous, writeCache, readCache, mmap int
	for _, item := range []struct {
		db  *sql.DB
		q   string
		out any
	}{
		{writer, "SELECT sqlite_version()", &version},
		{writer, "PRAGMA synchronous", &synchronous},
		{writer, "PRAGMA cache_size", &writeCache},
		{readers, "PRAGMA cache_size", &readCache},
		{readers, "PRAGMA mmap_size", &mmap},
	} {
		if err := item.db.QueryRowContext(ctx, item.q).Scan(item.out); err != nil {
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
