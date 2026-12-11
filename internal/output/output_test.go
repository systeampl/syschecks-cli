package output

import (
	"bytes"
	"regexp"
	"strings"
	"testing"
)

func TestRenderQuietPrintsFirstColumn(t *testing.T) {
	var b bytes.Buffer
	tbl := Table{Cols: []string{"id", "name"}, Rows: []Row{{"id": 3, "name": "a"}, {"id": 5, "name": "b"}}}
	if err := Render(&b, "table", true, tbl); err != nil {
		t.Fatal(err)
	}
	if got := b.String(); got != "3\n5\n" {
		t.Fatalf("quiet = %q, want \"3\\n5\\n\"", got)
	}
}

func TestRenderJSON(t *testing.T) {
	var b bytes.Buffer
	tbl := Table{Cols: []string{"id"}, Rows: []Row{{"id": 3}}}
	if err := Render(&b, "json", false, tbl); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), `"id": 3`) {
		t.Fatalf("json = %q", b.String())
	}
}

// An empty row set is still a row set: the documented JSON shape is an array,
// and `... -o json | jq 'length'` is the advertised use. Encoding a nil slice
// gives `null`, which breaks every such pipeline.
func TestEmptyRowSetRendersAsAnArray(t *testing.T) {
	var b bytes.Buffer
	if err := Render(&b, "json", false, Table{Cols: []string{"id"}, Rows: nil}); err != nil {
		t.Fatalf("Render: %v", err)
	}
	if got := strings.TrimSpace(b.String()); got != "[]" {
		t.Fatalf("empty row set rendered as %q, want %q", got, "[]")
	}
}

// --quiet short-circuited before the format switch, so a bad --output was
// accepted and the command exited 0.
func TestQuietStillRejectsAnUnknownFormat(t *testing.T) {
	var b bytes.Buffer
	err := Render(&b, "xml", true, Table{Cols: []string{"id"}, Rows: []Row{{"id": 1}}})
	if err == nil {
		t.Fatal("Render(quiet, format=xml) accepted an unknown format")
	}
}

// --no-color was a documented flag nothing read. Colour is decided here: only
// for a terminal, and never when the user turned it off.
func TestShouldColor(t *testing.T) {
	var buf bytes.Buffer
	if ShouldColor(&buf, false) {
		t.Error("ShouldColor(non-terminal) = true, want false")
	}
	if ShouldColor(&buf, true) {
		t.Error("ShouldColor(--no-color) = true, want false")
	}
}

func TestTableColorsTheStatusColumn(t *testing.T) {
	tbl := Table{Cols: []string{"id", "status"}, Rows: []Row{{"id": 1, "status": "DOWN"}}}

	var colored bytes.Buffer
	if err := Render(&colored, "table", false, tbl, WithColor(true)); err != nil {
		t.Fatalf("Render: %v", err)
	}
	if !strings.Contains(colored.String(), "\x1b[") {
		t.Fatalf("coloured table has no ANSI: %q", colored.String())
	}

	var plain bytes.Buffer
	if err := Render(&plain, "table", false, tbl); err != nil {
		t.Fatalf("Render: %v", err)
	}
	if strings.Contains(plain.String(), "\x1b[") {
		t.Fatalf("plain table contains ANSI: %q", plain.String())
	}
}

// Colour must not change what the data looks like once the escapes are stripped
// — the column layout is computed before they are added.
func TestColorDoesNotChangeTheLayout(t *testing.T) {
	tbl := Table{Cols: []string{"id", "status"}, Rows: []Row{{"id": 1, "status": "UP"}, {"id": 22, "status": "DOWN"}}}

	var colored, plain bytes.Buffer
	_ = Render(&colored, "table", false, tbl, WithColor(true))
	_ = Render(&plain, "table", false, tbl)

	stripped := ansiPattern.ReplaceAllString(colored.String(), "")
	if stripped != plain.String() {
		t.Fatalf("stripped coloured output %q != plain %q", stripped, plain.String())
	}
}

var ansiPattern = regexp.MustCompile("\x1b\\[[0-9;]*m")

// JSON numbers decode into float64, and %v prints large ones in scientific notation:
// an incident id came out as "2.774001e+06". Ids are the one thing a CLI must print
// verbatim — they get pasted into the next command.
func TestIntegralNumbersRenderAsIntegers(t *testing.T) {
	tbl := Table{Cols: []string{"id"}, Rows: []Row{{"id": float64(2774001)}}}

	var table bytes.Buffer
	if err := Render(&table, "table", false, tbl); err != nil {
		t.Fatalf("Render: %v", err)
	}
	if !strings.Contains(table.String(), "2774001") {
		t.Fatalf("table rendered %q, want the plain integer", table.String())
	}

	var quiet bytes.Buffer
	if err := Render(&quiet, "table", true, tbl); err != nil {
		t.Fatalf("Render: %v", err)
	}
	if strings.TrimSpace(quiet.String()) != "2774001" {
		t.Fatalf("quiet rendered %q, want %q", quiet.String(), "2774001")
	}
}

func TestFractionalNumbersKeepTheirValue(t *testing.T) {
	var b bytes.Buffer
	_ = Render(&b, "table", true, Table{Cols: []string{"x"}, Rows: []Row{{"x": 99.9}}})
	if strings.TrimSpace(b.String()) != "99.9" {
		t.Fatalf("rendered %q, want %q", b.String(), "99.9")
	}
}

// A table with rows but no columns (e.g. an untyped {} API response with no
// fields to key on) used to panic in the --quiet path: it indexed t.Cols[0]
// unconditionally, with no bounds check for an empty Cols slice. Regression
// test for that crash — one row, zero columns, quiet mode.
func TestRenderQuietWithNoColumnsDoesNotPanic(t *testing.T) {
	var b bytes.Buffer
	tbl := Table{Cols: nil, Rows: []Row{{}}}
	if err := Render(&b, "table", true, tbl); err != nil {
		t.Fatalf("Render: %v", err)
	}
	if got := b.String(); got != "\n" {
		t.Fatalf("quiet with no columns = %q, want a single blank line", got)
	}
}

func TestNilCellsRenderAsDash(t *testing.T) {
	var b bytes.Buffer
	tbl := Table{Cols: []string{"id", "label"}, Rows: []Row{{"id": 1, "label": nil}}}
	if err := Render(&b, "table", false, tbl); err != nil {
		t.Fatalf("Render: %v", err)
	}
	if strings.Contains(b.String(), "<nil>") {
		t.Fatalf("table rendered literal <nil>: %q", b.String())
	}
	if !strings.Contains(b.String(), "-") {
		t.Fatalf("table did not render '-' for nil cell: %q", b.String())
	}
}

func TestColorOnlyAffectsStatusColumnNotCheckName(t *testing.T) {
	tbl := Table{
		Cols: []string{"id", "name", "status"},
		Rows: []Row{{"id": 1, "name": "NEW API", "status": "DOWN"}},
	}
	var colored bytes.Buffer
	if err := Render(&colored, "table", false, tbl, WithColor(true)); err != nil {
		t.Fatalf("Render: %v", err)
	}
	out := colored.String()
	if strings.Contains(out, "\x1b[36mNEW\x1b[0m") {
		t.Fatalf("check name word 'NEW' must not be colored: %q", out)
	}
	if !strings.Contains(out, "\x1b[31mDOWN\x1b[0m") {
		t.Fatalf("status column 'DOWN' must be colored red: %q", out)
	}
}

func TestRenderSingleObjectJSONAndYAML(t *testing.T) {
	tbl := Table{Cols: []string{"id", "name"}, Rows: []Row{{"id": 1, "name": "web", "kind": "check"}}}

	var j bytes.Buffer
	if err := Render(&j, "json", false, tbl, WithSingleObject(true)); err != nil {
		t.Fatalf("Render json: %v", err)
	}
	if !strings.HasPrefix(strings.TrimSpace(j.String()), "{") {
		t.Fatalf("single object json should start with '{', got: %q", j.String())
	}

	var y bytes.Buffer
	if err := Render(&y, "yaml", false, tbl, WithSingleObject(true)); err != nil {
		t.Fatalf("Render yaml: %v", err)
	}
	if strings.HasPrefix(strings.TrimSpace(y.String()), "-") {
		t.Fatalf("single object yaml should not be a list, got: %q", y.String())
	}
}

func TestRenderDetailViewVerticalTable(t *testing.T) {
	tbl := Table{
		Cols: []string{"check_id", "max_status"},
		Rows: []Row{{"check_id": 392, "max_status": "DEGRADED"}},
	}
	var b bytes.Buffer
	if err := Render(&b, "table", false, tbl, WithDetailView(true)); err != nil {
		t.Fatalf("Render detail view: %v", err)
	}
	out := b.String()
	if !strings.Contains(out, "FIELD") || !strings.Contains(out, "check_id") || !strings.Contains(out, "392") {
		t.Fatalf("detail view output = %q", out)
	}
}
