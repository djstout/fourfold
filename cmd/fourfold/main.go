// Fourfold: an interactive model of four dimensions — regular polytopes,
// a 4D fractal, 4D data exploration and spacetime worldlines.
//
// Run with `go run ./cmd/fourfold`
package main

import (
	"flag"
	"fmt"
	"os"
	"runtime/pprof"

	"fourfold/internal/app"
)

func main() {
	var o app.Options
	flag.StringVar(&o.Show, "show", "", "start in: shapes, fractal, data or spacetime")
	flag.IntVar(&o.Shape, "shape", 0, "start with a polytope: 1=5-cell 2=8-cell 3=16-cell 4=24-cell (5 = fractal)")
	flag.IntVar(&o.Preset, "preset", 0, "fractal preset to start with (1-6)")
	flag.IntVar(&o.Scenario, "scenario", 0, "spacetime example to start with (1-4)")
	flag.StringVar(&o.Sample, "sample", "", "bundled dataset to open: iris or penguins")
	flag.StringVar(&o.DataPath, "data", "", "CSV file to open in the data explorer")
	flag.StringVar(&o.ScenePath, "scene", "", "saved view (.json) to open")
	flag.StringVar(&o.Mode, "mode", "", "starting view: shadow or slice")
	flag.Float64Var(&o.Slice, "slice", 0, "starting slice position in w (−1.8 to 1.8)")
	flag.BoolVar(&o.Tour, "tour", false, "start the grand tour in the data explorer")
	flag.StringVar(&o.Record, "record", "", "record \"gif\" or PNG \"frames\" to exports/, then quit (use with -seconds)")
	flag.Float64Var(&o.Seconds, "seconds", 6, "length of a -record recording in seconds")
	flag.BoolVar(&o.Welcome, "welcome", false, "show the welcome screen even when other flags are given")
	flag.StringVar(&o.ShotPath, "shot", "", "save a PNG of the window after about two seconds, then quit")
	iconset := flag.String("write-iconset", "", "write the app icon as a macOS .iconset folder, then quit")
	cpuprofile := flag.String("cpuprofile", "", "write a CPU profile to this file (for performance work)")
	flag.Parse()

	o.PlainStart = flag.NFlag() == 0
	flag.Visit(func(f *flag.Flag) { o.SliceSet = o.SliceSet || f.Name == "slice" })

	if *iconset != "" {
		exitOn(app.WriteIconset(*iconset))
		return
	}
	if *cpuprofile != "" {
		f, err := os.Create(*cpuprofile)
		exitOn(err)
		exitOn(pprof.StartCPUProfile(f))
		defer pprof.StopCPUProfile()
	}
	if err := app.Run(o); err != nil {
		pprof.StopCPUProfile()
		exitOn(err)
	}
}

func exitOn(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "fourfold:", err)
		os.Exit(1)
	}
}
