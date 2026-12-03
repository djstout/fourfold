package dataset

import (
	"bytes"
	"embed"
	"encoding/csv"
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	"fourfold/internal/geom"
)

//go:embed samples/*.csv
var sampleFS embed.FS

// Sample is a dataset bundled with the app.
type Sample struct{ Key, Name, File, Credit string }

// Samples are real four-measurement datasets that show structure in 4D.
var Samples = []Sample{
	{"iris", "Iris flowers", "samples/iris.csv", "R. A. Fisher (1936), via the UCI Machine Learning Repository"},
	{"penguins", "Palmer penguins", "samples/penguins.csv", "Gorman, Williams & Fraser (2014), via the palmerpenguins R package"},
}

// DataExtent is how far from the centre the data is scaled along each axis.
const DataExtent = 1.6

// Dataset is a table loaded from CSV. Numeric columns can be mapped to the four axes;
// columns with a few distinct text values can colour the points.
type Dataset struct {
	Name    string
	Source  string // "sample:<key>", "file:<path>" or "dropped:<name>"
	CSV     []byte // original file, kept so scenes can embed it
	Columns []string
	Numeric []bool
	Raw     [][]string
	Num     [][]float64 // [row][col]; NaN where missing or not numeric
	Min     []float64
	Max     []float64
	Cats    [][]string // per column: distinct values for categorical columns (≤ 12), else nil
}

// LoadSample loads one of the bundled datasets by key.
func LoadSample(key string) (*Dataset, error) {
	for _, s := range Samples {
		if s.Key != key {
			continue
		}
		b, err := sampleFS.ReadFile(s.File)
		if err != nil {
			return nil, err
		}
		d, err := ParseCSV(s.File, b)
		if err != nil {
			return nil, err
		}
		d.Name, d.Source = s.Name, "sample:"+key
		return d, nil
	}
	return nil, fmt.Errorf("no sample dataset named %q", key)
}

func isMissing(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "na", "nan", "null", "n/a", "?", "-":
		return true
	}
	return false
}

// detectDelimiter picks comma, tab or semicolon from the first line.
func detectDelimiter(b []byte) rune {
	line := b
	if i := bytes.IndexByte(b, '\n'); i >= 0 {
		line = b[:i]
	}
	best, n := ',', bytes.Count(line, []byte{','})
	for _, d := range []rune{'\t', ';'} {
		if c := bytes.Count(line, []byte(string(d))); c > n {
			best, n = d, c
		}
	}
	return best
}

// ParseCSV reads a delimited text table. The first row is used as column names
// unless every field in it is a number.
func ParseCSV(name string, b []byte) (*Dataset, error) {
	r := csv.NewReader(bytes.NewReader(b))
	r.Comma = detectDelimiter(b)
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	r.LazyQuotes = true
	all, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("could not read %s: %w", filepath.Base(name), err)
	}
	var recs [][]string
	for _, rec := range all {
		if len(rec) == 1 && strings.TrimSpace(rec[0]) == "" {
			continue
		}
		recs = append(recs, rec)
	}
	if len(recs) < 2 {
		return nil, fmt.Errorf("%s has no data rows", filepath.Base(name))
	}

	header, rows := recs[0], recs[1:]
	allNum := true
	for _, f := range header {
		if _, err := strconv.ParseFloat(strings.TrimSpace(f), 64); err != nil {
			allNum = false
			break
		}
	}
	if allNum {
		rows = recs
		header = make([]string, len(recs[0]))
		for i := range header {
			header[i] = fmt.Sprintf("column %d", i+1)
		}
	}
	nc := len(header)
	for i := range header {
		header[i] = strings.TrimSpace(header[i])
	}

	d := &Dataset{
		Name:    strings.TrimSuffix(filepath.Base(name), filepath.Ext(name)),
		CSV:     b,
		Columns: header,
		Numeric: make([]bool, nc),
		Min:     make([]float64, nc),
		Max:     make([]float64, nc),
		Cats:    make([][]string, nc),
	}
	for _, rec := range rows {
		row := make([]string, nc)
		copy(row, rec)
		d.Raw = append(d.Raw, row)
	}
	d.Num = make([][]float64, len(d.Raw))
	for i := range d.Num {
		d.Num[i] = make([]float64, nc)
	}

	for c := range nc {
		ok, total := 0, 0
		for _, row := range d.Raw {
			if isMissing(row[c]) {
				continue
			}
			total++
			if _, err := strconv.ParseFloat(strings.TrimSpace(row[c]), 64); err == nil {
				ok++
			}
		}
		d.Numeric[c] = total > 0 && float64(ok) >= 0.9*float64(total)

		lo, hi := math.Inf(1), math.Inf(-1)
		seen := map[string]bool{}
		var cats []string
		for i, row := range d.Raw {
			v := strings.TrimSpace(row[c])
			f := math.NaN()
			if d.Numeric[c] && !isMissing(v) {
				if x, err := strconv.ParseFloat(v, 64); err == nil {
					f, lo, hi = x, math.Min(lo, x), math.Max(hi, x)
				}
			}
			d.Num[i][c] = f
			if !d.Numeric[c] && !isMissing(v) && !seen[v] {
				seen[v] = true
				cats = append(cats, v)
			}
		}
		d.Min[c], d.Max[c] = lo, hi
		if !d.Numeric[c] && len(cats) <= 12 {
			d.Cats[c] = cats
		}
	}
	if len(d.NumericCols()) == 0 {
		return nil, fmt.Errorf("%s has no numeric columns to plot", filepath.Base(name))
	}
	return d, nil
}

// NumericCols lists the columns that can be used as axes.
func (d *Dataset) NumericCols() []int {
	var out []int
	for c, n := range d.Numeric {
		if n {
			out = append(out, c)
		}
	}
	return out
}

// ColourCols lists the columns that can colour points: categorical first, then numeric.
func (d *Dataset) ColourCols() []int {
	var out []int
	for c := range d.Columns {
		if d.Cats[c] != nil {
			out = append(out, c)
		}
	}
	return append(out, d.NumericCols()...)
}

// DefaultAxes maps the first four numeric columns to x, y, z, w (-1 where there are fewer).
func (d *Dataset) DefaultAxes() [4]int {
	axes := [4]int{-1, -1, -1, -1}
	for i, c := range d.NumericCols() {
		if i == 4 {
			break
		}
		axes[i] = c
	}
	return axes
}

// DefaultColour is the first categorical column with 2–12 values, or -1.
func (d *Dataset) DefaultColour() int {
	for c := range d.Columns {
		if len(d.Cats[c]) >= 2 {
			return c
		}
	}
	return -1
}

// ColumnIndex finds a column by name, or -1.
func (d *Dataset) ColumnIndex(name string) int {
	for i, c := range d.Columns {
		if c == name {
			return i
		}
	}
	return -1
}

// CatIndex returns which category a row falls in for a categorical column, or -1.
func (d *Dataset) CatIndex(col, row int) int {
	v := strings.TrimSpace(d.Raw[row][col])
	for i, c := range d.Cats[col] {
		if c == v {
			return i
		}
	}
	return -1
}

// Point places a row in 4D using the chosen columns, each scaled to ±DataExtent.
// It reports false when a chosen value is missing.
func (d *Dataset) Point(row int, axes [4]int) (geom.Vec4, bool) {
	var p geom.Vec4
	for k, c := range axes {
		if c < 0 {
			continue
		}
		v := d.Num[row][c]
		if math.IsNaN(v) {
			return p, false
		}
		if span := d.Max[c] - d.Min[c]; span > 0 {
			p[k] = ((v-d.Min[c])/span*2 - 1) * DataExtent
		}
	}
	return p, true
}

// Fraction returns where a value sits in its numeric column's range, 0..1.
func (d *Dataset) Fraction(col, row int) float64 {
	v := d.Num[row][col]
	if math.IsNaN(v) || d.Max[col] <= d.Min[col] {
		return 0.5
	}
	return (v - d.Min[col]) / (d.Max[col] - d.Min[col])
}
