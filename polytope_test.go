package main

import (
	"math"
	"testing"
)

func TestPolytopeCounts(t *testing.T) {
	want := map[ShapeKind][3]int{ // vertices, edges, faces
		Cell5:     {5, 10, 10},
		Tesseract: {16, 32, 24},
		Cell16:    {8, 24, 32},
		Cell24:    {24, 96, 96},
	}
	for k, w := range want {
		p := NewPolytope(k)
		got := [3]int{len(p.Verts), len(p.Edges), len(p.Faces)}
		if got != w {
			t.Errorf("%s: got V,E,F = %v, want %v", p.Name, got, w)
		}
		// Euler characteristic of a 4D polytope's boundary: V - E + F - C = 0.
		if chi := got[0] - got[1] + got[2] - p.Cells; chi != 0 {
			t.Errorf("%s: V-E+F-C = %d, want 0", p.Name, chi)
		}
		for _, v := range p.Verts {
			if math.Abs(norm(v)-Circumradius) > 1e-9 {
				t.Errorf("%s: vertex %v not on circumsphere", p.Name, v)
			}
		}
	}
}

func TestTesseractMidSliceIsCube(t *testing.T) {
	p := NewPolytope(Tesseract)
	segs := p.SliceSegments(p.Verts, 0)
	pts := p.SlicePoints(p.Verts, 0)
	if len(segs) != 12 || len(pts) != 8 {
		t.Fatalf("mid slice: got %d segments, %d corners; want a cube (12, 8)", len(segs), len(pts))
	}
}

func TestTesseractCornerFirstSliceIsOctahedron(t *testing.T) {
	p := NewPolytope(Tesseract)
	// Use the long diagonal (1,1,1,1)/2 as the w axis: vertices then sit at w = R·(sum of signs)/4.
	rv := make([]Vec4, len(p.Verts))
	for i, v := range p.Verts {
		rv[i] = v
		rv[i][3] = (v[0] + v[1] + v[2] + v[3]) / 2
	}
	cases := []struct {
		c       float64
		corners int
		what    string
	}{
		{-0.75 * Circumradius, 4, "tetrahedron"},
		{-0.25 * Circumradius, 12, "truncated tetrahedron"},
		{0.25 * Circumradius, 12, "truncated tetrahedron"},
		{0.75 * Circumradius, 4, "tetrahedron"},
	}
	for _, tc := range cases {
		if got := len(p.SlicePoints(rv, tc.c)); got != tc.corners {
			t.Errorf("corner-first slice at w=%.2f: got %d corners, want %d (%s)", tc.c, got, tc.corners, tc.what)
		}
	}
}

func TestRotationPreservesEdgeLength(t *testing.T) {
	p := NewPolytope(Cell24)
	a := [6]float64{0.3, -1.1, 0.7, 2.2, 0.4, -0.9}
	l0 := dist2(p.Verts[p.Edges[0][0]], p.Verts[p.Edges[0][1]])
	for _, e := range p.Edges {
		l := dist2(Rotate(p.Verts[e[0]], a), Rotate(p.Verts[e[1]], a))
		if math.Abs(l-l0) > 1e-9 {
			t.Fatalf("edge length changed under rotation: %v vs %v", l, l0)
		}
	}
}

func TestViewToWorldInvertsCamera(t *testing.T) {
	g := NewGame()
	g.yaw, g.pitch = 0.7, -0.4
	p := Vec3{0.3, -1.2, 0.8}
	// camera() maps world → view; its view-space coordinates are recoverable from screen x/y/z.
	cy, sy := math.Cos(g.yaw), math.Sin(g.yaw)
	cp, sp := math.Cos(g.pitch), math.Sin(g.pitch)
	x1 := p[0]*cy + p[2]*sy
	z1 := -p[0]*sy + p[2]*cy
	view := Vec3{x1, p[1]*cp - z1*sp, p[1]*sp + z1*cp}
	back := g.viewToWorld(view)
	for i := range 3 {
		if math.Abs(back[i]-p[i]) > 1e-12 {
			t.Fatalf("viewToWorld(camera(p)) = %v, want %v", back, p)
		}
	}
}
