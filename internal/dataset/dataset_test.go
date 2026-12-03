package dataset

import (
	"math"
	"testing"
)

func TestIrisSample(t *testing.T) {
	d, err := LoadSample("iris")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Raw) != 150 || len(d.NumericCols()) != 4 {
		t.Fatalf("iris: %d rows, %d numeric columns; want 150, 4", len(d.Raw), len(d.NumericCols()))
	}
	sp := d.ColumnIndex("species")
	if sp < 0 || len(d.Cats[sp]) != 3 || d.DefaultColour() != sp {
		t.Fatalf("species should be the default colour column with 3 categories, got %v", d.Cats[sp])
	}
	for row := range d.Raw {
		p, ok := d.Point(row, d.DefaultAxes())
		if !ok {
			t.Fatalf("row %d has missing values", row)
		}
		for _, v := range p {
			if math.Abs(v) > DataExtent+1e-9 {
				t.Fatalf("row %d scaled outside ±%v: %v", row, DataExtent, p)
			}
		}
	}
}

func TestPenguinsMissingValues(t *testing.T) {
	d, err := LoadSample("penguins")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Raw) != 344 {
		t.Fatalf("got %d rows, want 344", len(d.Raw))
	}
	axes := d.DefaultAxes()
	want := []string{"bill_length_mm", "bill_depth_mm", "flipper_length_mm", "body_mass_g"}
	for i, c := range axes {
		if d.Columns[c] != want[i] {
			t.Errorf("axis %d = %s, want %s", i, d.Columns[c], want[i])
		}
	}
	ok := 0
	for row := range d.Raw {
		if _, good := d.Point(row, axes); good {
			ok++
		}
	}
	if ok != 342 { // two penguins have no measurements
		t.Errorf("%d complete rows, want 342", ok)
	}
}

func TestParseCSVVariants(t *testing.T) {
	d, err := ParseCSV("x.tsv", []byte("a\tb\tlabel\n1\t2\tp\n3\t4\tq\n"))
	if err != nil || len(d.NumericCols()) != 2 || d.Cats[2] == nil {
		t.Fatalf("tab-separated: %v %+v", err, d)
	}
	d, err = ParseCSV("y.csv", []byte("1,2,3\n4,5,6\n"))
	if err != nil || len(d.Raw) != 2 || d.Columns[0] != "column 1" {
		t.Fatalf("headerless: %v %+v", err, d)
	}
	if _, err := ParseCSV("z.csv", []byte("name\nann\nbob\n")); err == nil {
		t.Fatal("expected an error for a file with no numeric columns")
	}
}
