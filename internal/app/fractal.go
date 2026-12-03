package app

import (
	"fmt"
	"log"
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"fourfold/internal/geom"
)

// A quaternion Julia set is the 4D analogue of the familiar 2D Julia set:
// the quaternions q whose orbit under q → q² + c stays bounded. It is a solid
// object in four dimensions, so — like the polytopes — we can only look at
// 3D slices of it. The shader ray-marches the slice w = g.slice, after the
// set has been rotated through 4D by the same six rotation planes.

// JuliaPreset is a named value of the constant c.
type JuliaPreset struct {
	Name string
	C    geom.Vec4
}

// JuliaPresets are values of c that give well-known connected, detailed shapes.
var JuliaPresets = []JuliaPreset{
	{"Coral", geom.Vec4{-0.291, -0.399, 0.339, 0.437}},
	{"Twin lobes", geom.Vec4{-0.2, 0.8, 0, 0}},
	{"Seashell", geom.Vec4{-0.445, 0.339, -0.0889, -0.562}},
	{"Thorns", geom.Vec4{-0.213, -0.041, -0.563, -0.560}},
	{"Bubbles", geom.Vec4{0.185, 0.478, 0.125, -0.392}},
	{"Dendrite", geom.Vec4{-0.125, -0.256, 0.847, 0.0895}},
}

// fracScale maps world units to quaternion units, so the set is about the size of the polytopes.
const fracScale = 0.85

const juliaShader = `//kage:unit pixels
package main

var Resolution vec2
var Scale float
var CamPos vec3
var CamRight vec3
var CamUp vec3
var CamFwd vec3
var Dist float
var A0 vec4
var A1 vec4
var A2 vec4
var A3 vec4
var SliceW float
var C vec4
var FracScale float
var WNeg vec3
var WPos vec3

// toQ turns a point of our 3D space (plus the slice's w) into a quaternion,
// undoing the 4D rotation so the set itself stays fixed while space turns.
func toQ(p vec3) vec4 {
	v := vec4(p, SliceW) * FracScale
	return vec4(dot(A0, v), dot(A1, v), dot(A2, v), dot(A3, v))
}

func qsq(a vec4) vec4 {
	return vec4(a.x*a.x-dot(a.yzw, a.yzw), 2.0*a.x*a.yzw)
}

func qmul(a, b vec4) vec4 {
	return vec4(a.x*b.x-dot(a.yzw, b.yzw), a.x*b.yzw+b.x*a.yzw+cross(a.yzw, b.yzw))
}

// de is a lower bound on the distance from p to the set (Hubbard–Douady style estimate).
func de(p vec3) float {
	q := toQ(p)
	dq := vec4(1.0, 0.0, 0.0, 0.0)
	for i := 0; i < 11; i++ {
		dq = 2.0 * qmul(q, dq)
		q = qsq(q) + C
		if dot(q, q) > 16.0 {
			break
		}
	}
	r := length(q)
	return 0.5 * r * log(r) / length(dq) / FracScale
}

func Fragment(dstPos vec4, srcPos vec2, color vec4) vec4 {
	// dstPos is in texture-atlas pixels; subtract the image's origin within the atlas.
	px := dstPos.xy - imageDstOrigin() - Resolution/2.0
	u := px.x / Scale
	v := -px.y / Scale
	rd := normalize(CamRight*u + CamUp*v + CamFwd*Dist)
	ro := CamPos

	// Only march inside the sphere that bounds the set.
	rb := 2.0 / FracScale
	b := dot(ro, rd)
	h := b*b - (dot(ro, ro) - rb*rb)
	if h < 0.0 {
		return vec4(0.0)
	}
	t := max(-b-sqrt(h), 0.0)
	tmax := -b + sqrt(h)

	hit := false
	steps := 0.0
	for i := 0; i < 110; i++ {
		d := de(ro + rd*t)
		if d < 0.0007*t {
			hit = true
			break
		}
		t += d * 0.9
		steps += 1.0
		if t > tmax {
			break
		}
	}
	if !hit {
		return vec4(0.0)
	}

	p := ro + rd*t
	e := 0.0006 * t
	k1 := vec3(1.0, -1.0, -1.0)
	k2 := vec3(-1.0, -1.0, 1.0)
	k3 := vec3(-1.0, 1.0, -1.0)
	k4 := vec3(1.0, 1.0, 1.0)
	n := normalize(k1*de(p+k1*e) + k2*de(p+k2*e) + k3*de(p+k3*e) + k4*de(p+k4*e))

	// Colour by the point's position along the set's own w axis (kata → ana).
	q := toQ(p)
	base := mix(WNeg, WPos, clamp(q.w*0.45+0.5, 0.0, 1.0))

	l := normalize(CamUp*0.7 - CamRight*0.5 - CamFwd*0.8)
	diff := max(dot(n, l), 0.0)
	hv := normalize(l - rd)
	spec := pow(max(dot(n, hv), 0.0), 40.0)
	rim := pow(1.0-max(dot(n, -rd), 0.0), 3.0)
	ao := clamp(1.0-steps/110.0*1.6, 0.25, 1.0)

	col := base*(0.18+0.85*diff)*ao + vec3(1.0)*spec*0.35 + base*rim*0.35
	return vec4(col, 1.0)
}
`

type fractalRenderer struct {
	shader *ebiten.Shader
	err    error
	img    *ebiten.Image
}

func (r *fractalRenderer) ensureShader() {
	if r.shader != nil || r.err != nil {
		return
	}
	r.shader, r.err = ebiten.NewShader([]byte(juliaShader))
	if r.err != nil {
		log.Printf("fractal shader: %v", r.err)
	}
}

// viewToWorld undoes the viewpoint rotation (yaw, then pitch) used by camera().
func (g *Game) viewToWorld(v geom.Vec3) geom.Vec3 {
	cy, sy := math.Cos(g.yaw), math.Sin(g.yaw)
	cp, sp := math.Cos(g.pitch), math.Sin(g.pitch)
	y := v[1]*cp + v[2]*sp
	z1 := -v[1]*sp + v[2]*cp
	x := v[0]*cy - z1*sy
	z := v[0]*sy + z1*cy
	return geom.Vec3{x, y, z}
}

func f32s(v ...float64) []float32 {
	out := make([]float32, len(v))
	for i, x := range v {
		out[i] = float32(x)
	}
	return out
}

func rgb(c interface{ RGBA() (r, g, b, a uint32) }) []float32 {
	r, gg, b, _ := c.RGBA()
	return []float32{float32(r) / 0xffff, float32(gg) / 0xffff, float32(b) / 0xffff}
}

// drawFractal ray-marches the current 3D slice of the Julia set at reduced
// resolution, then scales it up onto the stage.
func (g *Game) drawFractal(screen *ebiten.Image, sw, sh float64) {
	fr := &g.fr
	fr.ensureShader()
	if fr.err != nil {
		return
	}
	rf := 0.5 // render at half the physical resolution; the shader is heavy
	if g.scale < 1.5 {
		rf = 0.75
	}
	fw, fh := int(sw*rf), int(sh*rf)
	if fw < 1 || fh < 1 {
		return
	}
	if fr.img == nil || fr.img.Bounds().Dx() != fw || fr.img.Bounds().Dy() != fh {
		if fr.img != nil {
			fr.img.Deallocate()
		}
		fr.img = ebiten.NewImage(fw, fh)
	}
	fr.img.Clear()

	const D = 7.0
	pos := g.viewToWorld(geom.Vec3{0, 0, D})
	right := g.viewToWorld(geom.Vec3{1, 0, 0})
	up := g.viewToWorld(geom.Vec3{0, 1, 0})
	fwd := g.viewToWorld(geom.Vec3{0, 0, -1})
	var cols [4]geom.Vec4
	for i := range 4 {
		var e geom.Vec4
		e[i] = 1
		cols[i] = geom.Rotate(e, g.angle)
	}
	sc := math.Min(sw, sh) / 6.4 * g.zoom * rf

	op := &ebiten.DrawRectShaderOptions{Uniforms: map[string]any{
		"Resolution": f32s(float64(fw), float64(fh)),
		"Scale":      float32(sc),
		"CamPos":     f32s(pos[:]...),
		"CamRight":   f32s(right[:]...),
		"CamUp":      f32s(up[:]...),
		"CamFwd":     f32s(fwd[:]...),
		"Dist":       float32(D),
		"A0":         f32s(cols[0][:]...),
		"A1":         f32s(cols[1][:]...),
		"A2":         f32s(cols[2][:]...),
		"A3":         f32s(cols[3][:]...),
		"SliceW":     float32(g.slice),
		"C":          f32s(g.juliaC[:]...),
		"FracScale":  float32(fracScale),
		"WNeg":       rgb(colWNeg),
		"WPos":       rgb(colWPos),
	}}
	fr.img.DrawRectShader(fw, fh, fr.shader, op)

	dop := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	dop.GeoM.Scale(sw/float64(fw), sh/float64(fh))
	screen.DrawImage(fr.img, dop)
}

// updateJulia moves c toward the selected preset, or morphs through all presets.
func (g *Game) updateJulia() {
	n := len(JuliaPresets)
	if g.morph {
		g.morphT += dt / 6
		i := int(math.Floor(g.morphT))
		t := g.morphT - float64(i)
		t = t * t * (3 - 2*t)
		a, b := JuliaPresets[((i%n)+n)%n].C, JuliaPresets[((i+1)%n+n)%n].C
		for k := range 4 {
			g.juliaC[k] = a[k] + (b[k]-a[k])*t
		}
		g.juliaIdx = ((i % n) + n) % n
		return
	}
	target := JuliaPresets[g.juliaIdx].C
	for k := range 4 { // ease toward the target so preset changes animate
		g.juliaC[k] += (target[k] - g.juliaC[k]) * 0.08
	}
}

func (g *Game) stepPreset(d int) {
	n := len(JuliaPresets)
	g.morph = false
	g.juliaIdx = ((g.juliaIdx+d)%n + n) % n
}

func (g *Game) toggleMorph() {
	g.morph = !g.morph
	if g.morph {
		g.morphT = float64(g.juliaIdx)
	}
}

func (g *Game) juliaLabel() string {
	c := g.juliaC
	return fmt.Sprintf("c = (%+.2f, %+.2f, %+.2f, %+.2f)", c[0], c[1], c[2], c[3])
}
