package output

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

type Row = map[string]any

type Table struct {
	Cols []string
	Rows []Row
}

// Option tweaks a single Render call. Kept variadic so the many existing call
// sites that need no options stay as they are.
type Option func(*renderOpts)

type renderOpts struct {
	color        bool
	singleObject bool
	detailView   bool
}

// WithColor turns on ANSI colouring of the status column in table output.
// Callers decide with ShouldColor; Render never guesses.
func WithColor(on bool) Option { return func(o *renderOpts) { o.color = on } }

// WithSingleObject encodes a 1-row result as a single JSON/YAML object rather
// than a 1-element array. Used by single-item commands (get/create/update).
func WithSingleObject(on bool) Option { return func(o *renderOpts) { o.singleObject = on } }

// WithDetailView renders a 1-row table vertically as FIELD / VALUE pairs so
// wide single-item responses (such as incident get) stay readable on a
// terminal.
func WithDetailView(on bool) Option { return func(o *renderOpts) { o.detailView = on } }

// ShouldColor reports whether output written to w should be coloured: only a
// terminal, and never when the user passed --no-color.
func ShouldColor(w io.Writer, noColor bool) bool {
	if noColor {
		return false
	}
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// statusColors maps a check/incident status to its ANSI colour. Anything not
// listed is left alone.
var statusColors = map[string]string{
	"UP":        "\x1b[32m",
	"DOWN":      "\x1b[31m",
	"DEGRADED":  "\x1b[33m",
	"LATE":      "\x1b[33m",
	"PAUSED":    "\x1b[90m",
	"NEW":       "\x1b[36m",
	"RESOLVED":  "\x1b[32m",
	"ONGOING":   "\x1b[31m",
	"UNKNOWN":   "\x1b[90m",
	"SUSPENDED": "\x1b[90m",
}

// statusColNames lists column headers whose cells carry check/incident status
// values eligible for ANSI colouring. Restricting colouring to these columns
// avoids falsely colouring a check name like "NEW API" while leaving its
// actual DOWN status uncoloured.
var statusColNames = map[string]bool{
	"status":        true,
	"max_status":    true,
	"health_status": true,
}

// colorizeStatuses wraps status values in status columns of `rendered` with
// ANSI colour. It runs AFTER tabwriter has laid the table out: escape
// sequences are zero-width on a terminal, so adding them here cannot shift
// the columns.
func colorizeStatuses(rendered string, cols []string, rows []Row) string {
	lines := strings.Split(rendered, "\n")
	if len(lines) < 2 {
		return rendered
	}
	// Compute rune start offsets of each column from the rendered header line.
	offsets := headerColRuneOffsets(lines[0], cols)
	var statusCols []struct {
		name      string
		runeStart int
	}
	for i, c := range cols {
		if statusColNames[c] && i < len(offsets) && offsets[i] >= 0 {
			statusCols = append(statusCols, struct {
				name      string
				runeStart int
			}{name: c, runeStart: offsets[i]})
		}
	}
	if len(statusCols) == 0 {
		return rendered
	}
	for i := 0; i < len(rows) && i+1 < len(lines); i++ {
		line := lines[i+1]
		// Walk right-to-left so inserting ANSI sequences does not shift
		// earlier rune positions on the same line.
		for j := len(statusCols) - 1; j >= 0; j-- {
			sc := statusCols[j]
			val := cell(rows[i][sc.name])
			color, ok := statusColors[val]
			if !ok {
				continue
			}
			line = colorizeAtRune(line, sc.runeStart, val, color)
		}
		lines[i+1] = line
	}
	return strings.Join(lines, "\n")
}

// headerColRuneOffsets locates each column header's starting rune index in the
// tabwriter-rendered header line.
func headerColRuneOffsets(header string, cols []string) []int {
	offsets := make([]int, len(cols))
	bytePos := 0
	for i, c := range cols {
		idx := strings.Index(header[bytePos:], c)
		if idx < 0 {
			offsets[i] = -1
			continue
		}
		absByte := bytePos + idx
		offsets[i] = utf8.RuneCountInString(header[:absByte])
		bytePos = absByte + len(c)
	}
	return offsets
}

// colorizeAtRune wraps val with color when line starts with val at runeStart.
func colorizeAtRune(line string, runeStart int, val, color string) string {
	runes := []rune(line)
	valRunes := []rune(val)
	if runeStart < 0 || runeStart+len(valRunes) > len(runes) {
		return line
	}
	if string(runes[runeStart:runeStart+len(valRunes)]) != val {
		return line
	}
	return string(runes[:runeStart]) + color + val + "\x1b[0m" + string(runes[runeStart+len(valRunes):])
}

// cell renders one value for the human-facing formats. Nil values print as "-"
// instead of Go's "<nil>". JSON numbers arrive as float64, and %v prints them
// with an exponent once they get long enough -- an incident id came out as
// "2.774001e+06". Integral values print as integers; anything fractional keeps
// its own formatting.
func cell(v any) string {
	if v == nil {
		return "-"
	}
	if f, ok := v.(float64); ok && f == math.Trunc(f) && math.Abs(f) < 1e15 {
		return strconv.FormatInt(int64(f), 10)
	}
	return fmt.Sprintf("%v", v)
}

func Render(w io.Writer, format string, quiet bool, t Table, opts ...Option) error {
	var o renderOpts
	for _, opt := range opts {
		opt(&o)
	}
	// Validate the format before anything else: --quiet used to short-circuit
	// first, so `-o xml -q` printed rows and exited 0 while `-o xml` alone was
	// rejected.
	switch format {
	case "json", "yaml", "table", "":
	default:
		return fmt.Errorf("unknown output format %q", format)
	}

	if quiet {
		// A table with no columns (e.g. rendering an untyped {} response) has
		// nothing to key the first cell off of: print a blank line per row
		// rather than indexing t.Cols[0] out of range.
		for _, r := range t.Rows {
			if len(t.Cols) == 0 {
				fmt.Fprintln(w)
				continue
			}
			fmt.Fprintln(w, cell(r[t.Cols[0]]))
		}
		return nil
	}

	// An empty result is still a row set. A nil slice encodes as `null`, which
	// breaks `-o json | jq` pipelines the exit-code contract invites.
	rows := t.Rows
	if rows == nil {
		rows = []Row{}
	}

	switch format {
	case "json":
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		if o.singleObject && len(rows) == 1 {
			return enc.Encode(rows[0])
		}
		return enc.Encode(rows)
	case "yaml":
		if o.singleObject && len(rows) == 1 {
			return yaml.NewEncoder(w).Encode(rows[0])
		}
		return yaml.NewEncoder(w).Encode(rows)
	case "table", "":
		if o.detailView && len(rows) == 1 {
			var laid bytes.Buffer
			tw := tabwriter.NewWriter(&laid, 0, 2, 2, ' ', 0)
			fmt.Fprintln(tw, "FIELD\tVALUE")
			for _, c := range t.Cols {
				fmt.Fprintf(tw, "%s\t%s\n", c, cell(rows[0][c]))
			}
			if err := tw.Flush(); err != nil {
				return err
			}
			_, err := io.WriteString(w, laid.String())
			return err
		}
		var laid bytes.Buffer
		tw := tabwriter.NewWriter(&laid, 0, 2, 2, ' ', 0)
		for i, c := range t.Cols {
			if i > 0 {
				fmt.Fprint(tw, "\t")
			}
			fmt.Fprint(tw, c)
		}
		fmt.Fprintln(tw)
		for _, r := range rows {
			for i, c := range t.Cols {
				if i > 0 {
					fmt.Fprint(tw, "\t")
				}
				fmt.Fprint(tw, cell(r[c]))
			}
			fmt.Fprintln(tw)
		}
		if err := tw.Flush(); err != nil {
			return err
		}
		out := laid.String()
		if o.color {
			out = colorizeStatuses(out, t.Cols, rows)
		}
		_, err := io.WriteString(w, out)
		return err
	default:
		return fmt.Errorf("unknown output format %q", format)
	}
}
