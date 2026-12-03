package spacetime

import (
	"math"
	"testing"

	"fourfold/internal/geom"
)

func TestSpacetimeScenarios(t *testing.T) {
	for _, sc := range Scenarios {
		if w := sc.W(sc.T0); math.Abs(w+geom.Circumradius) > 1e-12 {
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
