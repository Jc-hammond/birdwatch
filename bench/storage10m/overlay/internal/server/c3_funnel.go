//go:build birdwatch_c3

package server

import (
	"context"
	"time"

	"github.com/ncruces/go-sqlite3"
)

var c3FunnelSQL = c3Statements("funnel")

func c3PrepareInts(db *sqlite3.Conn, query string, args ...int64) (*sqlite3.Stmt, error) {
	stmt, _, err := db.Prepare(query)
	if err != nil {
		return nil, err
	}
	for i, value := range args {
		if err := stmt.BindInt64(i+1, value); err != nil {
			stmt.Close()
			return nil, err
		}
	}
	return stmt, nil
}

func (s *Server) c3Funnel(ctx context.Context, project int64, days int, first, second string) (any, error) {
	var entered, converted int64
	err := s.db.C3NativeRead(ctx, func(db *sqlite3.Conn) error {
		names, _, err := db.Prepare(c3FunnelSQL["names"])
		if err != nil {
			return err
		}
		defer names.Close()
		if err := names.BindInt64(1, project); err != nil {
			return err
		}
		if err := names.BindText(2, first); err != nil {
			return err
		}
		if err := names.BindText(3, second); err != nil {
			return err
		}
		if !names.Step() {
			return names.Err()
		}
		end := time.Now().UTC()
		start := c3Start(end, days)
		left, err := c3PrepareInts(db, c3FunnelSQL["stream"], project, names.ColumnInt64(0), start.UnixMicro(), end.UnixMicro())
		if err != nil {
			return err
		}
		defer left.Close()
		right, err := c3PrepareInts(db, c3FunnelSQL["stream"], project, names.ColumnInt64(1), start.UnixMicro(), end.UnixMicro())
		if err != nil {
			return err
		}
		defer right.Close()
		entered, converted = c3MergeFunnel(left, right)
		if err := left.Err(); err != nil {
			return err
		}
		return right.Err()
	})
	return record{"entered": entered, "converted": converted}, err
}

func c3MergeFunnel(first, second *sqlite3.Stmt) (entered, converted int64) {
	var nextPerson int64
	advance := func() {
		nextPerson = 0
		if second.Step() {
			nextPerson = second.ColumnInt64(0)
		}
	}
	advance()
	var previous int64
	for first.Step() {
		person := first.ColumnInt64(0)
		if person == previous {
			continue
		}
		previous = person
		entered++
		for nextPerson > 0 && nextPerson < person {
			advance()
		}
		if nextPerson != person {
			continue
		}
		firstTime := first.ColumnInt64(1)
		for nextPerson == person {
			secondTime := second.ColumnInt64(1)
			if secondTime > firstTime || secondTime == firstTime && second.ColumnInt64(2) > first.ColumnInt64(2) {
				converted++
				break
			}
			advance()
		}
	}
	return
}

func (q c3Report) referenceFunnel(first, second string) (any, error) {
	var firstID, secondID int64
	if err := q.db.QueryRow(c3FunnelSQL["names"], q.project, first, second).Scan(&firstID, &secondID); err != nil {
		return nil, err
	}
	var entered, converted int64
	err := q.db.QueryRow(c3FunnelSQL["reference"], q.project, firstID, secondID, q.start.UnixMicro(), q.end.UnixMicro()).Scan(&entered, &converted)
	return record{"entered": entered, "converted": converted}, err
}
