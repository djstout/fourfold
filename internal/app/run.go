package app

import (
	"fmt"
	"os"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"

	"fourfold/internal/geom"
	"fourfold/internal/spacetime"
)

// Options are the start-up settings, normally filled from command-line flags.
// Zero values mean "use the default".
type Options struct {
	Show       string  // shapes, fractal, data or spacetime
	Shape      int     // 1–4 picks a polytope; 5 opens the fractal
	Preset     int     // fractal preset, 1–6
	Scenario   int     // spacetime example, 1–4
	Sample     string  // bundled dataset: iris or penguins
	DataPath   string  // CSV file to open
	ScenePath  string  // saved view (.json) to open
	Mode       string  // shadow or slice
	Slice      float64 // starting slice position, used when SliceSet
	SliceSet   bool
	Tour       bool    // start the data grand tour
	Record     string  // gif or frames: record, then quit
	Seconds    float64 // length of a Record run
	Welcome    bool    // force the welcome screen
	ShotPath   string  // save a picture of the window after ~2 s, then quit
	PlainStart bool    // no flags were given: show the welcome screen unless it was turned off
}

// Run opens the window and runs the app until it is closed.
func Run(o Options) error {
	switch o.Record {
	case "", "gif", "frames":
	default:
		return fmt.Errorf("unknown -record %q: use gif or frames", o.Record)
	}

	ebiten.SetWindowSize(1320, 840)
	ebiten.SetWindowSizeLimits(1040, 680, -1, -1)
	ebiten.SetWindowIcon(windowIcons())
	ebiten.SetWindowTitle("Fourfold")
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)

	g := NewGame()
	if o.ShotPath == "" && o.Record == "" { // scripted runs neither read nor change saved preferences
		g.prefsPath = prefsFile()
		g.prefs = loadPrefs(g.prefsPath)
	}
	g.showExplainer = !g.prefs.HideExplainer
	g.showWelcome = o.Welcome || (o.PlainStart && !g.prefs.HideWelcome)
	g.shotPath = o.ShotPath
	g.autoRec, g.autoSecs = o.Record, o.Seconds

	switch {
	case o.Shape >= 1 && o.Shape <= len(geom.ShapeOrder):
		g.setShape(geom.ShapeOrder[o.Shape-1])
	case o.Shape == 5:
		g.setScene(SceneFractal)
	}
	if o.Scenario >= 1 && o.Scenario <= len(spacetime.Scenarios) {
		g.scenarioIdx = o.Scenario - 1
		g.setScene(SceneSpacetime)
	}
	switch strings.ToLower(o.Show) {
	case "":
	case "shapes":
		g.setScene(ScenePolytope)
	case "fractal":
		g.setScene(SceneFractal)
	case "data":
		g.setScene(SceneData)
	case "spacetime":
		g.setScene(SceneSpacetime)
	default:
		return fmt.Errorf("unknown -show %q: use shapes, fractal, data or spacetime", o.Show)
	}
	if o.Preset >= 1 && o.Preset <= len(JuliaPresets) {
		g.juliaIdx = o.Preset - 1
		g.juliaC = JuliaPresets[g.juliaIdx].C
	}
	if o.Sample != "" {
		g.loadSampleData(o.Sample)
	}
	if o.DataPath != "" {
		b, err := os.ReadFile(o.DataPath)
		if err != nil {
			return err
		}
		g.openFile(o.DataPath, "file:"+o.DataPath, b)
	}
	if o.ScenePath != "" {
		b, err := os.ReadFile(o.ScenePath)
		if err != nil {
			return err
		}
		if err := g.LoadScene(b); err != nil {
			return err
		}
	}
	switch o.Mode {
	case "slice":
		g.mode = ModeSlice
	case "shadow":
		g.mode = ModeShadow
	}
	if o.SliceSet {
		g.slice, g.sweep = clamp(o.Slice, -geom.Circumradius, geom.Circumradius), false
	}
	if o.Tour && g.scene == SceneData {
		g.toggleTour()
	}

	if err := ebiten.RunGame(g); err != nil && err != ebiten.Termination {
		return err
	}
	return nil
}

// WriteIconset writes the app icon as a macOS .iconset folder.
func WriteIconset(dir string) error { return writeIconset(dir) }
