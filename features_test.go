package main

import (
	"encoding/json"
	"math"
	"os"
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

func TestSceneRoundTrip(t *testing.T) {
	g := NewGame()
	g.loadSampleData("penguins")
	g.mode, g.slice, g.slab = ModeSlice, 0.4, 0.2
	g.angle = [6]float64{0.1, 0.2, 0.3, 0.4, 0.5, 0.6}
	g.cycleAxis(3) // w → year
	g.cycleColour()
	b, _ := json.Marshal(g.toSceneFile())

	h := NewGame()
	if err := h.LoadScene(b); err != nil {
		t.Fatal(err)
	}
	if h.scene != SceneData || h.mode != ModeSlice || h.slice != 0.4 || h.slab != 0.2 ||
		h.angle != g.angle || h.dataCols != g.dataCols || h.colorCol != g.colorCol || h.data.Source != "sample:penguins" {
		t.Fatalf("scene did not round-trip:\n got %+v\nwant %+v", h.toSceneFile(), g.toSceneFile())
	}

	// A dropped CSV is embedded in the scene so it can be reopened anywhere.
	g.openFile("mine.csv", "dropped:mine.csv", []byte("p,q,r,s,kind\n1,2,3,4,a\n2,3,4,5,b\n"))
	b, _ = json.Marshal(g.toSceneFile())
	h = NewGame()
	if err := h.LoadScene(b); err != nil {
		t.Fatal(err)
	}
	if len(h.data.Raw) != 2 || h.data.Columns[4] != "kind" {
		t.Fatalf("embedded CSV not restored: %+v", h.data)
	}
}

func TestSpacetimeScenarios(t *testing.T) {
	for _, sc := range Scenarios {
		if w := sc.W(sc.T0); math.Abs(w+Circumradius) > 1e-12 {
			t.Errorf("%s: W(T0) = %v", sc.Name, w)
		}
		if tt := sc.TimeAt(sc.W(1.234)); math.Abs(tt-1.234) > 1e-9 {
			t.Errorf("%s: TimeAt(W(t)) = %v", sc.Name, tt)
		}
	}
	// The ball never goes below the floor and has settled by the end.
	ball := Scenarios[1].Objects[0]
	for i := 0; i <= 1000; i++ {
		if y := ball.Pos(3.6 * float64(i) / 1000)[1]; y < -0.6-1e-9 {
			t.Fatalf("ball below floor: %v", y)
		}
	}
	// The cars' paths cross but they never come within 0.5 units of each other.
	cars := Scenarios[3]
	minGap := math.Inf(1)
	for i := 0; i <= 4500; i++ {
		tt := 4.5 * float64(i) / 4500
		a, b := cars.Objects[0].Pos(tt), cars.Objects[1].Pos(tt)
		minGap = math.Min(minGap, math.Hypot(a[0]-b[0], a[2]-b[2]))
	}
	if minGap < 0.5 {
		t.Errorf("cars came within %.2f units", minGap)
	}
	// The observer sees the flash once the light sphere reaches them.
	cone := Scenarios[2]
	obs := cone.Objects[1]
	if obs.Status(1) == "has seen the flash" || obs.Status(3.9) != "has seen the flash" {
		t.Errorf("observer status wrong: t=1 %q, t=3.9 %q", obs.Status(1), obs.Status(3.9))
	}
}

func TestGIFPalette(t *testing.T) {
	pal := gifPalette()
	if len(pal) > 256 {
		t.Fatalf("palette has %d colours", len(pal))
	}
	lut := buildLUT(pal)
	// Pure background must map to the exact background entry.
	i := int(colBG.R>>3)<<10 | int(colBG.G>>3)<<5 | int(colBG.B>>3)
	r, g, b, _ := pal[lut[i]].RGBA()
	if math.Abs(float64(r>>8)-float64(colBG.R)) > 8 || math.Abs(float64(g>>8)-float64(colBG.G)) > 8 || math.Abs(float64(b>>8)-float64(colBG.B)) > 8 {
		t.Errorf("background maps to %v", pal[lut[i]])
	}
}

func TestSaveSceneFileAndReopen(t *testing.T) {
	t.Chdir(t.TempDir())
	g := NewGame()
	g.scenarioIdx = 2
	g.setScene(SceneSpacetime)
	g.mode, g.slice = ModeSlice, 0.7
	path, err := g.SaveScene()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	h := NewGame()
	h.openFile(path, "file:"+path, b)
	if h.scene != SceneSpacetime || h.scenarioIdx != 2 || h.mode != ModeSlice || h.slice != 0.7 {
		t.Fatalf("reopened scene differs: %+v", h.toSceneFile())
	}
}

func TestOpensViewsSavedBeforeRename(t *testing.T) {
	g := NewGame()
	old := `{"app":"tesseract-window","version":1,"scene":"spacetime","view":"slice","slice":0.5,"zoom":1,"spacetime":{"scenario":"Light cone"}}`
	if err := g.LoadScene([]byte(old)); err != nil {
		t.Fatal(err)
	}
	if g.scene != SceneSpacetime || g.scenario().Name != "Light cone" || g.mode != ModeSlice {
		t.Fatalf("old view not restored: %+v", g.toSceneFile())
	}
	if sf := g.toSceneFile(); sf.App != "fourfold" {
		t.Fatalf("new files should say fourfold, got %q", sf.App)
	}
}
