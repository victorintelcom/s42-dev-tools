package tui

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// table is a result table parsed back from the text printed by the list and verify commands.
type table struct {
	title string
	cols  []string
	rows  [][]string
}

// segment is either a table or plain output lines.
type segment struct {
	lines []string
	tbl   *table
}

type doc []segment

var (
	titleLine = regexp.MustCompile(`^(.+) \((\d+)\)$`)
	colGap    = regexp.MustCompile(` {3,}`)
)

func parseDoc(text string) doc {
	lines := strings.Split(text, "\n")
	var d doc
	var plain []string
	flush := func() {
		if len(plain) > 0 {
			d = append(d, segment{lines: plain})
			plain = nil
		}
	}
	for i := 0; i < len(lines); {
		if t, n := parseTable(lines[i:]); t != nil {
			flush()
			d = append(d, segment{tbl: t})
			i += n
			continue
		}
		plain = append(plain, lines[i])
		i++
	}
	flush()
	return d
}

// parseTable recognises "title (n)", a header line, a rule line and the rows up to the next blank line.
func parseTable(lines []string) (*table, int) {
	if len(lines) < 4 {
		return nil, 0
	}
	m := titleLine.FindStringSubmatch(lines[0])
	if m == nil || strings.HasPrefix(lines[0], " ") || strings.HasPrefix(lines[0], "$ ") ||
		!strings.HasPrefix(lines[1], "  ") || !strings.HasPrefix(lines[2], "  ─") {
		return nil, 0
	}
	header := lines[1]
	starts := []int{2}
	for _, g := range colGap.FindAllStringIndex(header, -1) {
		starts = append(starts, g[1])
	}
	t := &table{title: m[1]}
	for i, s := range starts {
		end := len(header)
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		t.cols = append(t.cols, strings.TrimSpace(header[s:end]))
	}
	n := 3
	for _, l := range lines[3:] {
		if strings.TrimSpace(l) == "" {
			break
		}
		r := []rune(l)
		row := make([]string, len(starts))
		for i, s := range starts {
			end := len(r)
			if i+1 < len(starts) {
				end = min(starts[i+1], len(r))
			}
			if s < end {
				row[i] = strings.TrimSpace(string(r[s:end]))
			}
		}
		t.rows = append(t.rows, row)
		n++
	}
	return t, n
}

func colKey(c string) string { return strings.ToLower(strings.ReplaceAll(c, " ", "_")) }

// columns lists the distinct column keys in order of appearance.
func (d doc) columns() []string {
	var out []string
	seen := map[string]bool{}
	for _, s := range d {
		if s.tbl == nil {
			continue
		}
		for _, c := range s.tbl.cols {
			if k := colKey(c); !seen[k] {
				seen[k] = true
				out = append(out, k)
			}
		}
	}
	return out
}

type term struct{ col, val string }

// parseFilter splits the filter into AND-ed terms; "column:value" matches the start of one column's value (so status:active excludes Inactive).
func parseFilter(s string, known map[string]bool) []term {
	var out []term
	for _, f := range strings.Fields(strings.ToLower(s)) {
		if c, v, ok := strings.Cut(f, ":"); ok && known[c] {
			out = append(out, term{c, v})
		} else {
			out = append(out, term{"", f})
		}
	}
	return out
}

func (t *table) matches(row []string, terms []term) bool {
	for _, tm := range terms {
		ok := false
		for i, v := range row {
			lv := strings.ToLower(v)
			if tm.col == "" && strings.Contains(lv, tm.val) || tm.col != "" && colKey(t.cols[i]) == tm.col && strings.HasPrefix(lv, tm.val) {
				ok = true
				break
			}
		}
		if tm.col != "" && !t.hasCol(tm.col) {
			continue // the term targets a column of another table
		}
		if !ok {
			return false
		}
	}
	return true
}

func (t *table) hasCol(k string) bool {
	for _, c := range t.cols {
		if colKey(c) == k {
			return true
		}
	}
	return false
}

func lessValue(a, b string) bool {
	x, errA := strconv.ParseFloat(a, 64)
	y, errB := strconv.ParseFloat(b, 64)
	if errA == nil && errB == nil {
		return x < y
	}
	return strings.ToLower(a) < strings.ToLower(b)
}

// render prints the table filtered and sorted in the same layout the commands use.
func (t *table) render(terms []term, sortCol string, desc bool) []string {
	rows := make([][]string, 0, len(t.rows))
	for _, r := range t.rows {
		if t.matches(r, terms) {
			rows = append(rows, r)
		}
	}
	header := append([]string(nil), t.cols...)
	for i, c := range t.cols {
		if sortCol == "" || colKey(c) != sortCol {
			continue
		}
		sort.SliceStable(rows, func(a, b int) bool {
			if desc {
				return lessValue(rows[b][i], rows[a][i])
			}
			return lessValue(rows[a][i], rows[b][i])
		})
		header[i] += " ▲"
		if desc {
			header[i] = c + " ▼"
		}
	}
	count := fmt.Sprint(len(t.rows))
	if len(rows) != len(t.rows) {
		count = fmt.Sprintf("%d/%d", len(rows), len(t.rows))
	}
	out := []string{fmt.Sprintf("%s (%s)", t.title, count)}
	if len(rows) == 0 {
		return append(out, "  no matching rows")
	}
	widths := make([]int, len(header))
	for i, h := range header {
		widths[i] = utf8.RuneCountInString(h)
	}
	for _, r := range rows {
		for i, v := range r {
			widths[i] = max(widths[i], utf8.RuneCountInString(v))
		}
	}
	line := func(vals []string) string {
		var b strings.Builder
		b.WriteString("  ")
		for i, v := range vals {
			b.WriteString(v)
			if i < len(vals)-1 {
				b.WriteString(strings.Repeat(" ", widths[i]-utf8.RuneCountInString(v)+3))
			}
		}
		return b.String()
	}
	total := 3 * (len(widths) - 1)
	for _, w := range widths {
		total += w
	}
	out = append(out, line(header), "  "+strings.Repeat("─", total))
	for _, r := range rows {
		out = append(out, line(r))
	}
	return out
}

func (d doc) render(filter, sortCol string, desc bool) string {
	known := map[string]bool{}
	for _, c := range d.columns() {
		known[c] = true
	}
	terms := parseFilter(filter, known)
	var lines []string
	for _, s := range d {
		if s.tbl == nil {
			lines = append(lines, s.lines...)
		} else {
			lines = append(lines, s.tbl.render(terms, sortCol, desc)...)
		}
	}
	return strings.Join(lines, "\n")
}

func (d doc) hasTables() bool {
	for _, s := range d {
		if s.tbl != nil {
			return true
		}
	}
	return false
}
