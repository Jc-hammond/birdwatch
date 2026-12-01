"""Instrument only a scratch copy of C1's source tree."""
from pathlib import Path
import sys

scratch, experiment = map(Path, sys.argv[1:3])
layout, driver, settings, extra, method = sys.argv[3:]
if method == "merge" and (layout != "indexed" or driver != "ncruces"):
    raise ValueError("the merged streams use the indexed ncruces layout")


def patch(file, old, new, count=1):
    path = scratch / file
    source = path.read_text()
    if source.count(old) != count:
        raise ValueError(f"{file}: expected {count} occurrences of {old!r}")
    path.write_text(source.replace(old, new))


def install(source, target):
    (scratch / target).write_text((experiment / source).read_text().removeprefix("//go:build ignore\n\n"))


patch("bench/load.go", 'rows[i] = event{eventName, "person_" + strconv.Itoa(rng.Intn(max(1, count/10))),',
    '''pool := max(1,count/10)
        person := rng.Intn(pool)
        if first+i < pool {
            person = first+i
        }
        rows[i] = event{eventName, "person_" + strconv.Itoa(person),''')
if extra == "uuid":
    patch("bench/load.go", 'Properties map[string]int `json:"properties"`',
          'Properties map[string]int `json:"properties"`\n\tUUID string `json:"uuid"`')
    patch("bench/load.go", 'map[string]int{"screen": rng.Intn(8)}}',
          'map[string]int{"screen": rng.Intn(8)}, fmt.Sprintf("%08x-0000-4000-8000-%012x", first+i,first+i)}')
patch("bench/main.go", 'Rate     float64', 'Visitors int `json:"visitors"`\n\tRate     float64')
patch("bench/main.go", 'len(overview.Current) == 0 || overview.Current[0] != float64(count)',
      'len(overview.Current) < 2 || overview.Current[0] != float64(count) || overview.Current[1] != float64(max(1,count/10))')
patch("bench/main.go", "overview count differs from the acknowledged events in the 30-day window",
      "overview event or visitor count differs from the 30-day fixture")
patch("bench/main.go", "r.Rate = float64(count)", "r.Visitors = max(1,count/10)\n\tr.Rate = float64(count)")
patch("bench/main.go", '{"event names", "names?days=30"},', '{"overview 7-day", "overview?days=7"}, {"event names", "names?days=30"},')
patch("bench/main.go", "var overview struct{ Current []float64 }", "var overview struct{ Current []float64 }\n\t\t\tvar list struct{ Total *int }")
patch("bench/main.go", "response = &overview\n\t\t\t}",
      'response = &overview\n\t\t\t} else if report.name == "events" || report.name == "people" { response = &list }')
patch("bench/main.go", "if response != nil && (len(overview", 'if report.name == "overview" && (len(overview')
patch("bench/main.go", "samples = append(samples, elapsed)", '''if (report.name == "events" && (list.Total == nil || *list.Total != count)) ||
                (report.name == "people" && (list.Total == nil || *list.Total != r.Visitors)) {
                    return r, errors.New("list total differs from the 30-day fixture")
                }
                samples = append(samples, elapsed)''')
if layout == "indexed" and method != "merge":
    patch("bench/main.go", "for _, report := range", "var funnelCheck [2]int64\n\tfor _, report := range")
    patch("bench/main.go", '{"funnel", "funnel?days=30&first=page_view&second=event_1"},',
          '{"funnel", "funnel?days=30&first=page_view&second=event_1"}, {"funnel grouped", "funnel?days=30&first=page_view&second=event_1&c3_group=1"},')
    patch("bench/main.go", "var list struct{ Total *int }", "var list struct{ Total *int }\n\t\t\tvar funnel struct{ Entered, Converted int64 }")
    patch("bench/main.go", "response = &list }", 'response = &list } else if report.name == "funnel" || report.name == "funnel grouped" { response = &funnel }')
    patch("bench/main.go", "samples = append(samples, elapsed)", '''if report.name == "funnel" {
        funnelCheck = [2]int64{funnel.Entered, funnel.Converted}
    }
    if report.name == "funnel grouped" && funnelCheck != [2]int64{funnel.Entered, funnel.Converted} {
        return r, errors.New("the two exact funnel queries disagree")
    }
    samples = append(samples, elapsed)''')
if method == "merge":
    patch("bench/main.go", '{"overview 7-day", "overview?days=7"},',
          '{"overview 7-day", "overview?days=7"}, {"overview 1-day", "overview?days=1"}, {"overview 14-day", "overview?days=14"},')
    patch("bench/main.go", "var list struct{ Total *int }",
          "var list struct{ Total *int }\n\t\t\tvar funnel struct{ Entered, Converted int64 }")
    patch("bench/main.go", "response = &list }", 'response = &list } else if report.name == "funnel" { response = &funnel }')
    patch("bench/main.go", "samples = append(samples, elapsed)", '''
            if report.name == "funnel" && len(samples) == 4 {
                check := funnel
                if err = request(ctx, "GET", s.url+path+report.query+"&c3_seek=1", nil, 200, &check); err != nil {
                   return r, err
                }
                if check != funnel {
                   return r, errors.New("the merged and seek-based funnel counts disagree")
                }
            }
            samples = append(samples, elapsed)''')
# Surface every SQL error in the private tool's stderr, without changing service logs.
if extra == "debug":
    patch("bench/server.go", "cmd.Dir = dir", "cmd.Dir = dir\n\tcmd.Stderr = os.Stderr")
    patch("internal/server/server.go", "} else if !errors.As(err, &f) {", '} else if !errors.As(err, &f) {\n\t\t\ts.log.Print(err)')

install("connection.go", "internal/storage/c3settings.go")
driver_name = {"ncruces": "sqlite3", "modernc": "sqlite", "mattn": "sqlite3"}[driver]
binding = {"modernc": "modernc.org/sqlite", "mattn": "github.com/mattn/go-sqlite3"}.get(driver)
if binding:
    if driver == "mattn":
        # Keep ncruces' driver for the compiled but unused C1 path under a private SQL name.
        p = scratch / "internal/storage/storage.go"
        p.write_text(p.read_text().replace('"sqlite3", fileURI', '"ncruces-c3", fileURI'))
    patch("internal/storage/c3settings.go", 'import (',
          f'import (\n\t_ "{binding}"')
patch("internal/storage/c3settings.go", ")\n\n// C3 only.", f''')

const C3_SETTINGS = "{settings}"
const C3_DRIVER = "{driver_name}"
const C3_MATTN = {str(driver == "mattn").lower()}

 // C3 only.'''.replace("\n //", "\n//"))
if layout == "current":
    if driver != "ncruces":
        raise ValueError("the C1 layout uses its own driver's hash function")
    patch("internal/storage/storage.go", "return s, nil", '''if err := c3Settings(ctx, writer, readers); err != nil {
        s.Close()
        return nil, err
    }
    return s, nil''')
    sys.exit()

for source, target in [
    ("compact.go", "internal/storage/c3compact.go"),
    ("capture.go", "internal/server/c3capture.go"),
    ("reports.go", "internal/server/c3reports.go"),
    ("schema.sql", "internal/storage/c3schema.sql"),
    ("write.sql", "internal/server/c3write.sql"),
    ("reports.sql", "internal/server/c3reports.sql"),
]:
    install(source, target)
if method == "merge":
    install("native_read.go", "internal/storage/c3_native_read.go")
    install("native_funnel.go", "internal/server/c3_native_funnel.go")
    patch("internal/server/c3reports.go", "return func(r *http.Request) (any, error) {", '''return func(r *http.Request) (any, error) {
        if kind == "funnel" && r.URL.Query().Get("c3_seek") != "1" {
            return s.c3NativeFunnel(r)
        }''')
patch("internal/storage/c3compact.go", "//go:embed", f'const C3_LAYOUT = "{layout}"\n\n//go:embed')
patch("internal/server/c3capture.go", "//go:embed", f"const C3_INDEXED = {str(layout == 'indexed').lower()}\n\n//go:embed")
patch("internal/storage/storage.go", 'return open(ctx, path, true)', '''path, err := filepath.Abs(path)
    if err != nil { return nil, err }
    f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
    existing := errors.Is(err, os.ErrExist)
    if err != nil && !existing { return nil, err }
    if f != nil {
        if err = f.Close(); err != nil { return nil, err }
    }
    return openC3(ctx, path, existing)''')
patch("internal/storage/storage.go", "const readTimeout = 5", "const readTimeout = 55")
patch("cmd/birdwatch/main.go", '''retentionDone := make(chan struct{})
	go func() { defer close(retentionDone); db.RunRetention(ctx, log.Default()) }()
	defer func() { stop(); <-retentionDone }()
	''', "")
patch("cmd/birdwatch/main.go", "WriteTimeout:                 30", "WriteTimeout:                 60")
patch("internal/server/server.go", '"GET": s.readReport(kind)', '"GET": s.c3Report(kind)')
patch("internal/server/capture.go", "for i := 0; i < max(1, len(batch)); i++ {",
      "staged := c3Batch{uuid: make(map[string]bool)}\n\t\tfor i := 0; i < max(1, len(batch)); i++ {")
patch("internal/server/capture.go", "storeEvent(ctx, tx, project, item,", "storeEvent(ctx, tx, project, &staged, item,")
patch("internal/server/capture.go", "return rollback\n\t\t}\n\t\treturn nil",
      "return rollback\n\t\t}\n\t\treturn staged.write(ctx,tx,project)")
patch("internal/server/capture.go", "project int64, item fields", "project int64, batch *c3Batch, item fields")
patch("internal/server/capture.go", '''var exists bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM events WHERE project_id=?1 AND uuid=?2) OR
 EXISTS(SELECT 1 FROM expired_receipts WHERE project_id=?1 AND digest=receipt_hash(?2))`, project, id).Scan(&exists); err != nil || exists {''',
      '''if batch.uuid[id] { return true,nil }
        var exists bool
        if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM events WHERE project_id=?1 AND uuid=?2)`, project, id).Scan(&exists); err != nil || exists {''')
patch("internal/server/capture.go", '''_, err = tx.ExecContext(ctx, "INSERT INTO events(id,project_id,event,distinct_id,timestamp,properties,uuid) VALUES((SELECT max(coalesce((SELECT max(id) FROM events),0),(SELECT max(deleted_max_id) FROM projects))+1),?,?,?,?,?,?)", project, name, person, ts.Format(stamp), props, uuid)
	return false, err''',
      '''batch.add(name,person,ts.UnixMicro(),c3Day(ts),props,uuid)
    return false,nil''')
