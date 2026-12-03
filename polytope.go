package main

import (
	"fmt"
	"math"
	"sort"
)

// Vec4 is a point in four-dimensional space: x, y, z, w.
type Vec4 [4]float64

// Vec3 is a point in our three-dimensional space.
type Vec3 [3]float64

// Circumradius is the distance from the centre to every vertex after normalisation.
const Circumradius = 1.8

// ShapeKind identifies one of the regular 4D polytopes the app can show.
type ShapeKind int

const (
	Cell5 ShapeKind = iota
	Tesseract
	Cell16
	Cell24
)

// ShapeOrder is the order shapes appear in the UI and on the number keys.
var ShapeOrder = []ShapeKind{Cell5, Tesseract, Cell16, Cell24}

// Polytope is a 4D shape described by its vertices, edges and 2D faces.
type Polytope struct {
	Kind     ShapeKind
	Name     string
	Schlafli string
	Cells    int
	Verts    []Vec4
	Edges    [][2]int
	Faces    [][]int // each face lists its vertices in cycle order
}

type shapeInfo struct {
	name, schlafli  string
	cells, faceSize int
	gen             func() []Vec4
}

var shapes = map[ShapeKind]shapeInfo{
	Cell5: {"5-cell", "{3,3,3}", 5, 3, func() []Vec4 {
		phi := (1 + math.Sqrt(5)) / 2
		return []Vec4{{2, 0, 0, 0}, {0, 2, 0, 0}, {0, 0, 2, 0}, {0, 0, 0, 2}, {phi, phi, phi, phi}}
	}},
	Tesseract: {"8-cell (tesseract)", "{4,3,3}", 8, 4, func() []Vec4 {
		var v []Vec4
		for i := range 16 {
			var p Vec4
			for b := range 4 {
				if (i>>b)&1 == 1 {
					p[b] = 1
				} else {
					p[b] = -1
				}
			}
			v = append(v, p)
		}
		return v
	}},
	Cell16: {"16-cell", "{3,3,4}", 16, 3, func() []Vec4 {
		var v []Vec4
		for a := range 4 {
			for _, s := range []float64{1, -1} {
				var p Vec4
				p[a] = s
				v = append(v, p)
			}
		}
		return v
	}},
	Cell24: {"24-cell", "{3,4,3}", 24, 3, func() []Vec4 {
		var v []Vec4
		for i := range 4 {
			for j := i + 1; j < 4; j++ {
				for _, s := range []float64{1, -1} {
					for _, t := range []float64{1, -1} {
						var p Vec4
						p[i], p[j] = s, t
						v = append(v, p)
					}
				}
			}
		}
		return v
	}},
}

// NewPolytope builds a shape centred at the origin with every vertex at Circumradius.
// Edges are the vertex pairs at the minimum distance; faces are found from the edge graph.
func NewPolytope(k ShapeKind) *Polytope {
	info := shapes[k]
	verts := info.gen()
	n := len(verts)

	var c Vec4
	for _, v := range verts {
		for i := range 4 {
			c[i] += v[i] / float64(n)
		}
	}
	maxN := 0.0
	for i := range verts {
		for j := range 4 {
			verts[i][j] -= c[j]
		}
		maxN = max(maxN, norm(verts[i]))
	}
	for i := range verts {
		for j := range 4 {
			verts[i][j] *= Circumradius / maxN
		}
	}

	minD := math.Inf(1)
	for i := range n {
		for j := i + 1; j < n; j++ {
			minD = min(minD, dist2(verts[i], verts[j]))
		}
	}
	adj := make([]map[int]bool, n)
	for i := range adj {
		adj[i] = map[int]bool{}
	}
	var edges [][2]int
	for i := range n {
		for j := i + 1; j < n; j++ {
			if dist2(verts[i], verts[j]) < minD*1.01 {
				edges = append(edges, [2]int{i, j})
				adj[i][j], adj[j][i] = true, true
			}
		}
	}

	var faces [][]int
	if info.faceSize == 3 {
		// Every triangle in these edge graphs is a real 2D face.
		for _, e := range edges {
			a, b := e[0], e[1]
			for c := range adj[a] {
				if c > b && adj[b][c] {
					faces = append(faces, []int{a, b, c})
				}
			}
		}
	} else {
		// In a hypercube graph, every 4-cycle is a square face.
		seen := map[string]bool{}
		for a := range n {
			nb := keys(adj[a])
			for i := range nb {
				for j := i + 1; j < len(nb); j++ {
					b, c := nb[i], nb[j]
					for d := range adj[b] {
						if d != a && adj[c][d] {
							key := []int{a, b, c, d}
							sort.Ints(key)
							ks := fmt.Sprint(key)
							if !seen[ks] {
								seen[ks] = true
								faces = append(faces, []int{a, b, d, c})
							}
						}
					}
				}
			}
		}
	}

	return &Polytope{Kind: k, Name: info.name, Schlafli: info.schlafli, Cells: info.cells,
		Verts: verts, Edges: edges, Faces: faces}
}

// SliceSegments returns the cross-section of the (already rotated) shape where it
// crosses the 3D hyperplane w = c. Each 2D face that straddles the hyperplane
// contributes one line segment.
func (p *Polytope) SliceSegments(rv []Vec4, c float64) [][2]Vec3 {
	var segs [][2]Vec3
	for _, f := range p.Faces {
		var hits []Vec3
		for i := range f {
			a, b := rv[f[i]], rv[f[(i+1)%len(f)]]
			if pt, ok := crossing(a, b, c); ok {
				hits = append(hits, pt)
			}
		}
		if len(hits) == 2 {
			segs = append(segs, [2]Vec3{hits[0], hits[1]})
		}
	}
	return segs
}

// SlicePoints returns where edges pierce the hyperplane w = c: the corners of the cross-section.
func (p *Polytope) SlicePoints(rv []Vec4, c float64) []Vec3 {
	var pts []Vec3
	for _, e := range p.Edges {
		if pt, ok := crossing(rv[e[0]], rv[e[1]], c); ok {
			pts = append(pts, pt)
		}
	}
	return pts
}

func crossing(a, b Vec4, c float64) (Vec3, bool) {
	da, db := a[3]-c, b[3]-c
	if (da < 0) == (db < 0) {
		return Vec3{}, false
	}
	t := da / (da - db)
	return Vec3{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t}, true
}

// Plane is a 4D rotation plane spanned by two axes.
type Plane struct {
	Name string
	I, J int
}

// Planes lists the six rotation planes of 4D space. The last three involve w.
var Planes = [6]Plane{{"XY", 0, 1}, {"XZ", 0, 2}, {"YZ", 1, 2}, {"XW", 0, 3}, {"YW", 1, 3}, {"ZW", 2, 3}}

// Rotate applies a rotation in each of the six planes, in order.
func Rotate(v Vec4, angles [6]float64) Vec4 {
	for k, pl := range Planes {
		a := angles[k]
		if a == 0 {
			continue
		}
		c, s := math.Cos(a), math.Sin(a)
		x, y := v[pl.I], v[pl.J]
		v[pl.I], v[pl.J] = x*c-y*s, x*s+y*c
	}
	return v
}

func norm(v Vec4) float64 { return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2] + v[3]*v[3]) }

func dist2(a, b Vec4) float64 {
	s := 0.0
	for i := range 4 {
		s += (a[i] - b[i]) * (a[i] - b[i])
	}
	return s
}

func keys(m map[int]bool) []int {
	out := make([]int, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}
