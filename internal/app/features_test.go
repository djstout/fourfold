package app

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"fourfold/internal/geom"
)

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

func TestViewToWorldInvertsCamera(t *testing.T) {
	g := NewGame()
	g.yaw, g.pitch = 0.7, -0.4
	p := geom.Vec3{0.3, -1.2, 0.8}
	// camera() maps world → view; its view-space coordinates are recoverable from screen x/y/z.
	cy, sy := math.Cos(g.yaw), math.Sin(g.yaw)
	cp, sp := math.Cos(g.pitch), math.Sin(g.pitch)
	x1 := p[0]*cy + p[2]*sy
	z1 := -p[0]*sy + p[2]*cy
	view := geom.Vec3{x1, p[1]*cp - z1*sp, p[1]*sp + z1*cp}
	back := g.viewToWorld(view)
	for i := range 3 {
		if math.Abs(back[i]-p[i]) > 1e-12 {
			t.Fatalf("viewToWorld(camera(p)) = %v, want %v", back, p)
		}
	}
}
