//go:build birdwatch_c3

package server

import (
	"embed"
	"strings"
)

//go:embed c3_sql/*.sql
var c3SQL embed.FS

func c3Statements(report string) map[string]string {
	file, err := c3SQL.ReadFile("c3_sql/" + report + ".sql")
	if err != nil {
		panic(err)
	}
	queries := make(map[string]string)
	for _, item := range strings.Split("\n"+string(file), "\n-- name: ")[1:] {
		name, query, _ := strings.Cut(item, "\n")
		queries[name] = strings.TrimSuffix(strings.TrimSpace(query), ";")
	}
	return queries
}
