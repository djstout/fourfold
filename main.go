// Fourfold: an interactive model of four dimensions — regular polytopes,
// a 4D fractal, 4D data exploration and spacetime worldlines.
//
// Run with `go run .`
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"runtime/pprof"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
)

func main() {
	show := flag.String("show", "", "start in: shapes, fractal, data or spacetime")
	shape := flag.Int("shape", 0, "start with a polytope: 1=5-cell 2=8-cell 3=16-cell 4=24-cell (5 = fractal)")
	preset := flag.Int("preset", 0, "fractal preset to start with (1-6)")
	scenario := flag.Int("scenario", 0, "spacetime scenario to start with (1-4)")
	sample := flag.String("sample", "", "bundled dataset to open: iris or penguins")
	data := flag.String("data", "", "CSV file to open in the data explorer")
	scene := flag.String("scene", "", "saved scene (.json) to open")
	mode := flag.String("mode", "", "starting view: shadow or slice")
	slice := flag.Float64("slice", 0, "starting slice position in w (−1.8 to 1.8)")
	tour := flag.Bool("tour", false, "start the grand tour in the data explorer")
	record := flag.String("record", "", "record \"gif\" or PNG \"frames\" to exports/, then quit (use with -seconds)")
	seconds := flag.Float64("seconds", 6, "length of a -record recording in seconds")
	welcome := flag.Bool("welcome", false, "show the welcome screen even when other flags are given")
	shot := flag.String("shot", "", "save a PNG of the window after about two seconds, then quit")
	iconset := flag.String("write-iconset", "", "write the app icon as a macOS .iconset folder, then quit")
	cpuprofile := flag.String("cpuprofile", "", "write a CPU profile to this file (for performance work)")
	flag.Parse()
	if *cpuprofile != "" {
		f, err := os.Create(*cpuprofile)
		if err != nil {
			log.Fatal(err)
		}
		if err := pprof.StartCPUProfile(f); err != nil {
			log.Fatal(err)
		}
		defer pprof.StopCPUProfile()
	}

	if *iconset != "" {
		if err := writeIconset(*iconset); err != nil {
			log.Fatal(err)
		}
		return
	}

	ebiten.SetWindowSize(1320, 840)
	ebiten.SetWindowSizeLimits(1040, 680, -1, -1)
	ebiten.SetWindowIcon(windowIcons())
	ebiten.SetWindowTitle("Fourfold")
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)

	g := NewGame()
	if *shot == "" && *record == "" { // scripted runs neither read nor change saved preferences
		g.prefsPath = prefsFile()
		g.prefs = loadPrefs(g.prefsPath)
	}
	g.showExplainer = !g.prefs.HideExplainer
	// A plain launch opens on the welcome screen (unless it was turned off).
	g.showWelcome = *welcome || (flag.NFlag() == 0 && !g.prefs.HideWelcome)
	g.shotPath = *shot
	switch *record {
	case "", "gif", "frames":
		g.autoRec, g.autoSecs = *record, *seconds
	default:
		fmt.Fprintf(os.Stderr, "unknown -record %q: use gif or frames\n", *record)
		os.Exit(2)
	}

	switch {
	case *shape >= 1 && *shape <= len(ShapeOrder):
		g.setShape(ShapeOrder[*shape-1])
	case *shape == 5:
		g.setScene(SceneFractal)
	}
	if *scenario >= 1 && *scenario <= len(Scenarios) {
		g.scenarioIdx = *scenario - 1
		g.setScene(SceneSpacetime)
	}
	switch strings.ToLower(*show) {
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
		fmt.Fprintf(os.Stderr, "unknown -show %q: use shapes, fractal, data or spacetime\n", *show)
		os.Exit(2)
	}
	if *preset >= 1 && *preset <= len(JuliaPresets) {
		g.juliaIdx = *preset - 1
		g.juliaC = JuliaPresets[g.juliaIdx].C
	}
	if *sample != "" {
		g.loadSampleData(*sample)
	}
	if *data != "" {
		b, err := os.ReadFile(*data)
		if err != nil {
			log.Fatal(err)
		}
		g.openFile(*data, "file:"+*data, b)
	}
	if *scene != "" {
		b, err := os.ReadFile(*scene)
		if err != nil {
			log.Fatal(err)
		}
		if err := g.LoadScene(b); err != nil {
			log.Fatal(err)
		}
	}
	switch *mode {
	case "slice":
		g.mode = ModeSlice
	case "shadow":
		g.mode = ModeShadow
	}
	sliceSet := false
	flag.Visit(func(f *flag.Flag) { sliceSet = sliceSet || f.Name == "slice" })
	if sliceSet {
		g.slice, g.sweep = clamp(*slice, -Circumradius, Circumradius), false
	}
	if *tour && g.scene == SceneData {
		g.toggleTour()
	}

	if err := ebiten.RunGame(g); err != nil && err != ebiten.Termination {
		log.Fatal(err)
	}
}
