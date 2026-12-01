//go:build ignore

package server

import (
	"net/http"
	"strconv"
	"time"

	"github.com/ncruces/go-sqlite3"
)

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

func (s *Server) c3NativeFunnel(r *http.Request) (any, error) {
	params := r.URL.Query()
	project, _ := strconv.ParseInt(r.PathValue("project"), 10, 64)
	days, _ := strconv.Atoi(params.Get("days"))
	var entered, converted int64
	err := s.db.C3NativeRead(r.Context(), func(db *sqlite3.Conn) error {
		names, _, err := db.Prepare(c3Queries["funnel_names"])
		if err != nil {
			return err
		}
		defer names.Close()
		if err := names.BindInt64(1, project); err != nil {
			return err
		}
		if err := names.BindText(2, params.Get("first")); err != nil {
			return err
		}
		if err := names.BindText(3, params.Get("second")); err != nil {
			return err
		}
		if !names.Step() {
			return names.Err()
		}
		end := time.Now().UTC()
		start := end.Truncate(24*time.Hour).AddDate(0, 0, 1-days)
		left, err := c3PrepareInts(db, c3Queries["funnel_stream"], project, names.ColumnInt64(0), start.UnixMicro(), end.UnixMicro())
		if err != nil {
			return err
		}
		defer left.Close()
		right, err := c3PrepareInts(db, c3Queries["funnel_stream"], project, names.ColumnInt64(1), start.UnixMicro(), end.UnixMicro())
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
