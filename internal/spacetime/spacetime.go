package spacetime

import (
	"fmt"
	"image/color"
	"math"

	"fourfold/internal/geom"
)

// In the spacetime scene the fourth axis is time. An object that moves through
// 3D space traces a curve through 4D spacetime — its worldline. Slicing the 4D
// picture at one value of w gives ordinary 3D space at one moment.

// WorldObject is something whose position is known at every time.
type WorldObject struct {
	Name   string
	Color  color.NRGBA
	Pos    func(t float64) geom.Vec3
	Status func(t float64) string // optional extra label, e.g. "sees the flash"
}

// LightCone is a flash of light at Origin and time T0, spreading at Speed.
type LightCone struct {
	Origin geom.Vec3
	T0     float64
	Speed  float64
}

// Radius is how far the light has spread by time t (0 before the flash).
func (c *LightCone) Radius(t float64) float64 { return math.Max(0, (t-c.T0)*c.Speed) }

// Scenario is one spacetime example.
type Scenario struct {
	Name, Blurb, Unit string
	T0, T1            float64
	Angles            [6]float64 // starting 4D rotation that puts time along a visible axis
	Objects           []WorldObject
	Cone              *LightCone
}

// W maps a time to the w coordinate (±Circumradius covers T0..T1).
func (s *Scenario) W(t float64) float64 {
	return -geom.Circumradius + 2*geom.Circumradius*(t-s.T0)/(s.T1-s.T0)
}

// TimeAt maps a w coordinate back to time.
func (s *Scenario) TimeAt(w float64) float64 {
	return s.T0 + (w+geom.Circumradius)/(2*geom.Circumradius)*(s.T1-s.T0)
}

// Event returns the object's point in spacetime at time t.
func (s *Scenario) Event(o WorldObject, t float64) geom.Vec4 {
	p := o.Pos(t)
	return geom.Vec4{p[0], p[1], p[2], s.W(t)}
}

var (
	colSun   = color.NRGBA{0xff, 0xc8, 0x57, 0xff}
	colEarth = color.NRGBA{0x3c, 0xd2, 0xf2, 0xff}
	colMoon  = color.NRGBA{0xc8, 0xcb, 0xe0, 0xff}
	colBall  = color.NRGBA{0xff, 0x8a, 0x4c, 0xff}
	colShip  = color.NRGBA{0x7b, 0xe0, 0x7b, 0xff}
	colObs   = color.NRGBA{0xff, 0x5d, 0x90, 0xff}
	colStar  = color.NRGBA{0xb1, 0x8c, 0xff, 0xff}
)

// Time-up view: rotating −90° in YW puts w on the screen's vertical axis
// (for motion that stays in the horizontal xz plane).
var TimeUp = [6]float64{0, 0, 0, 0, -math.Pi / 2, 0}

// Time-right view: rotating −90° in XW puts w along x, like a position–time graph.
var TimeRight = [6]float64{0, 0, 0, -math.Pi / 2, 0, 0}

// Scenarios are the built-in spacetime examples.
var Scenarios = buildScenarios()

func buildScenarios() []*Scenario {
	// Earth and Moon (distances not to scale).
	earth := func(t float64) geom.Vec3 {
		a := 2 * math.Pi * t / 365.25
		return geom.Vec3{1.15 * math.Cos(a), 0, 1.15 * math.Sin(a)}
	}
	moon := func(t float64) geom.Vec3 {
		e := earth(t)
		a := 2 * math.Pi * t / 27.32
		return geom.Vec3{e[0] + 0.3*math.Cos(a), 0, e[2] + 0.3*math.Sin(a)}
	}

	// Bouncing ball: dropped from 1.2 m, keeps 75% of its speed at each bounce.
	const g, h0, floor, e = 9.81, 1.2, -0.6, 0.75
	ball := func(t float64) geom.Vec3 {
		tFall := math.Sqrt(2 * h0 / g)
		if t < tFall {
			return geom.Vec3{0, floor + h0 - 0.5*g*t*t, 0}
		}
		t -= tFall
		v := e * g * tFall
		for range 40 {
			flight := 2 * v / g
			if t < flight {
				return geom.Vec3{0, floor + v*t - 0.5*g*t*t, 0}
			}
			t -= flight
			v *= e
		}
		return geom.Vec3{0, floor, 0}
	}

	// Light cone: a flash at the origin at t = 0, light moving at 0.4 units per second.
	cone := &LightCone{Origin: geom.Vec3{}, T0: 0, Speed: 0.4}
	sees := func(p geom.Vec3) func(float64) string {
		return func(t float64) string {
			d := math.Sqrt(p[0]*p[0] + p[1]*p[1] + p[2]*p[2])
			if d <= cone.Radius(t) {
				return "has seen the flash"
			}
			return fmt.Sprintf("flash arrives at t = %.1f s", d/cone.Speed)
		}
	}
	obs := geom.Vec3{1.1, 0, 0.5}
	star := geom.Vec3{-1.3, 0, -1.25}
	ship := func(t float64) geom.Vec3 { return geom.Vec3{-0.6 * cone.Speed * t, 0, 0} } // 60% of light speed

	// Crossing cars: both pass through the crossroads, 0.9 s apart.
	carA := func(t float64) geom.Vec3 { return geom.Vec3{-1.6 + 0.8*t, 0, 0} }
	carB := func(t float64) geom.Vec3 { return geom.Vec3{0, 0, -1.6 + 0.8*(t-0.9)} }
	gap := func(t float64) string {
		a, b := carA(t), carB(t)
		return fmt.Sprintf("gap to car A: %.2f", math.Hypot(a[0]-b[0], a[2]-b[2]))
	}

	return []*Scenario{
		{
			Name: "Earth and Moon", Unit: "days", T0: 0, T1: 365.25, Angles: TimeUp,
			Blurb: "One year of the Earth circling the Sun while the Moon circles the Earth. " +
				"In spacetime each orbit becomes a helix: the Earth's winds once, the Moon's about 13 times. " +
				"The Sun stays still, so its worldline is a straight line. Distances are not to scale.",
			Objects: []WorldObject{
				{Name: "Sun", Color: colSun, Pos: func(float64) geom.Vec3 { return geom.Vec3{} }},
				{Name: "Earth", Color: colEarth, Pos: earth},
				{Name: "Moon", Color: colMoon, Pos: moon},
			},
		},
		{
			Name: "Bouncing ball", Unit: "s", T0: 0, T1: 3.6, Angles: TimeRight,
			Blurb: "A ball dropped from 1.2 m that keeps 75% of its speed at each bounce. " +
				"With time running left to right, its worldline is the height-time graph from physics class: " +
				"a chain of parabolas that get smaller and closer together.",
			Objects: []WorldObject{{Name: "Ball", Color: colBall, Pos: ball}},
		},
		{
			Name: "Light cone", Unit: "s", T0: 0, T1: 4, Angles: TimeUp, Cone: cone,
			Blurb: "A flash at t = 0 sends light outward as a growing sphere. In spacetime that sphere sweeps out a cone. " +
				"Something learns about the flash only once its worldline enters the cone. The ship travels at 60% of light speed, " +
				"so it stays inside the cone.",
			Objects: []WorldObject{
				{Name: "Flash", Color: colSun, Pos: func(float64) geom.Vec3 { return geom.Vec3{} }},
				{Name: "Observer", Color: colObs, Pos: func(float64) geom.Vec3 { return obs }, Status: sees(obs)},
				{Name: "Distant star", Color: colStar, Pos: func(float64) geom.Vec3 { return star }, Status: sees(star)},
				{Name: "Ship", Color: colShip, Pos: ship},
			},
		},
		{
			Name: "Crossing cars", Unit: "s", T0: 0, T1: 4.5, Angles: TimeUp,
			Blurb: "Two cars drive through the same crossroads. From above their paths cross, " +
				"but in spacetime their worldlines pass 0.9 s apart, so they never meet. " +
				"A collision happens only where two worldlines touch.",
			Objects: []WorldObject{
				{Name: "Car A", Color: colEarth, Pos: carA},
				{Name: "Car B", Color: colObs, Pos: carB, Status: gap},
			},
		},
	}
}
