package app

import (
	"fmt"
	"image/color"
	"math"
	"sort"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"fourfold/internal/dataset"
	"fourfold/internal/geom"
	"fourfold/internal/spacetime"
)

// catColors tell categories apart on the dark background.
var catColors = []color.NRGBA{
	colWNeg, colWPos,
	{0xff, 0xc8, 0x57, 0xff}, {0x7b, 0xe0, 0x7b, 0xff}, {0xb1, 0x8c, 0xff, 0xff}, {0xff, 0x8a, 0x4c, 0xff},
	{0x5a, 0xd6, 0xc0, 0xff}, {0xe6, 0xe8, 0xf3, 0xff}, {0xf0, 0x6e, 0xe0, 0xff}, {0xa8, 0xc8, 0x4a, 0xff},
	{0x6a, 0x9c, 0xff, 0xff}, {0xd8, 0xa6, 0x7e, 0xff},
}

type screenPt struct{ x, y, z, f float64 }

type dataPt struct {
	row        int
	x, y, z, w float64
	f          float64
	in         bool // inside the slab (always true in projection view)
}

type tick struct {
	w float64
	c color.NRGBA
}

func withAlpha(c color.NRGBA, a float64) color.NRGBA {
	c.A = uint8(clamp(a, 0, 1) * 255)
	return c
}

// gradient runs from the kata colour (t=0) to the ana colour (t=1).
func gradient(t, alpha float64) color.NRGBA {
	t = clamp(t, 0, 1)
	lerp := func(a, b uint8) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*t) }
	return color.NRGBA{lerp(colWNeg.R, colWPos.R), lerp(colWNeg.G, colWPos.G), lerp(colWNeg.B, colWPos.B), uint8(255 * clamp(alpha, 0, 1))}
}

func wColor(w, alpha float64) color.NRGBA {
	return gradient((w+geom.Circumradius)/(2*geom.Circumradius), alpha)
}

// Draw renders one frame: the stage (the 4D picture) in its own image so that
// recordings and screenshots capture it alone, then the toolbar, status bar,
// side panel and overlays around it.
func (g *Game) Draw(screen *ebiten.Image) {
	_, oy, fw, fh := g.stageRect()
	sw, sh := int(fw), int(fh)
	if g.stageImg == nil || g.stageImg.Bounds().Dx() != sw || g.stageImg.Bounds().Dy() != sh {
		if g.stageImg != nil {
			g.stageImg.Deallocate()
		}
		g.stageImg = ebiten.NewImage(sw, sh)
	}
	st := g.stageImg
	g.drawStageBackground(st)

	switch g.scene {
	case ScenePolytope:
		g.drawPolytope(st, fw, fh)
	case SceneFractal:
		g.flushAll()
		g.drawFractal(st, fw, fh)
	case SceneData:
		g.drawData(st, fw, fh)
	case SceneSpacetime:
		g.drawSpacetime(st, fw, fh)
	}
	g.drawGauge(st, fw, fh)
	g.drawHUD(st)
	g.drawLegend(st, fw, fh)
	g.flushAll()

	if g.rec != nil {
		g.rec.Capture(st, g.frame)
	}
	if g.saveShot {
		g.saveShot = false
		g.saveStageShot(st)
	}

	screen.Fill(colChrome)
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(0, oy)
	screen.DrawImage(st, op)
	if g.scene == SceneData {
		g.drawDataTooltip(screen, fw, fh, oy)
	}
	modal := g.showWelcome || g.showHelp
	if !modal {
		g.drawWidgets(screen, g.stageUI, 0) // explanation card
	}
	g.drawStatusBar(screen)
	if g.showPanel {
		g.drawPanel(screen)
	}
	g.drawToolbar(screen)
	if modal {
		g.drawWidgets(screen, g.stageUI, 0)
	}
	g.drawTooltip(screen)
	g.flushAll()
	g.maybeScreenshot(screen)
}

// camera returns a function that turns a 3D point into stage coordinates,
// using the viewpoint's yaw and pitch and a mild 3D perspective.
func (g *Game) camera(sw, sh float64) func(geom.Vec3) screenPt {
	cy, sy := math.Cos(g.yaw), math.Sin(g.yaw)
	cp, sp := math.Cos(g.pitch), math.Sin(g.pitch)
	sc := math.Min(sw, sh) / 6.4 * g.zoom
	cx, cyy := sw/2, sh/2
	return func(p geom.Vec3) screenPt {
		x1 := p[0]*cy + p[2]*sy
		z1 := -p[0]*sy + p[2]*cy
		y2 := p[1]*cp - z1*sp
		z2 := p[1]*sp + z1*cp
		const D = 7.0
		f := D / (D - z2)
		return screenPt{cx + x1*f*sc, cyy - y2*f*sc, z2, f}
	}
}

func (g *Game) line(dst *ebiten.Image, a, b screenPt, width float64, c color.Color) {
	g.vStrokeLine(dst, float32(a.x), float32(a.y), float32(b.x), float32(b.y), float32(width*g.scale), c, true)
}

func (g *Game) dot(dst *ebiten.Image, p screenPt, r float64, c color.Color) {
	g.vDrawFilledCircle(dst, float32(p.x), float32(p.y), float32(r*g.scale), c, true)
}

// ---------- polytopes

func (g *Game) rotatedVerts() []geom.Vec4 {
	rv := make([]geom.Vec4, len(g.shape.Verts))
	for i, v := range g.shape.Verts {
		rv[i] = geom.Rotate(v, g.angle)
	}
	return rv
}

func (g *Game) drawPolytope(st *ebiten.Image, sw, sh float64) {
	rv := g.rotatedVerts()
	cam := g.camera(sw, sh)
	if g.mode == ModeShadow {
		pts := make([]screenPt, len(rv))
		for i, v := range rv {
			k := g.d4 / (g.d4 - v[3]) // 4D perspective: things further along +w look bigger
			pts[i] = cam(geom.Vec3{v[0] * k, v[1] * k, v[2] * k})
		}
		g.drawEdges(st, pts, rv, 1)
		return
	}
	ghost := make([]screenPt, len(rv))
	for i, v := range rv {
		ghost[i] = cam(geom.Vec3{v[0], v[1], v[2]})
	}
	g.drawEdges(st, ghost, rv, 0.16)
	for _, s := range g.shape.SliceSegments(rv, g.slice) {
		g.line(st, cam(s[0]), cam(s[1]), 2.4, colAccent)
	}
	for _, p := range g.shape.SlicePoints(rv, g.slice) {
		q := cam(p)
		g.dot(st, q, 3*q.f, colAccent)
	}
}

func (g *Game) drawEdges(dst *ebiten.Image, pts []screenPt, rv []geom.Vec4, alpha float64) {
	type edge struct {
		a, b int
		z    float64
	}
	es := make([]edge, len(g.shape.Edges))
	for i, e := range g.shape.Edges {
		es[i] = edge{e[0], e[1], (pts[e[0]].z + pts[e[1]].z) / 2}
	}
	sort.Slice(es, func(i, j int) bool { return es[i].z < es[j].z }) // far edges first
	for _, e := range es {
		depth := clamp((e.z+3)/6, 0, 1)
		c := wColor((rv[e.a][3]+rv[e.b][3])/2, alpha*(0.45+0.55*depth))
		g.line(dst, pts[e.a], pts[e.b], 0.9+2.0*depth, c)
	}
	if alpha < 0.5 {
		return
	}
	for i, p := range pts {
		g.dot(dst, p, 2.6*p.f, wColor(rv[i][3], 1))
	}
}

// ---------- data explorer

func (g *Game) rowColor(row int) color.NRGBA {
	d, c := g.data, g.colorCol
	switch {
	case c < 0:
		return colAccent
	case d.Cats[c] != nil:
		if i := d.CatIndex(c, row); i >= 0 {
			return catColors[i%len(catColors)]
		}
		return colMuted
	default:
		return gradient(d.Fraction(c, row), 1)
	}
}

func (g *Game) drawData(st *ebiten.Image, sw, sh float64) {
	d := g.data
	cam := g.camera(sw, sh)
	s := g.scale

	// Axis lines show where each column points after rotation. An axis that looks
	// short is mostly turned into the hidden w direction.
	origin := cam(geom.Vec3{})
	for k, name := range []string{"x", "y", "z", "w"} {
		c := g.dataCols[k]
		if c < 0 {
			continue
		}
		var e geom.Vec4
		e[k] = dataset.DataExtent * 1.15
		v := geom.Rotate(e, g.angle)
		tip := cam(geom.Vec3{v[0], v[1], v[2]})
		hidden := math.Abs(v[3]) / (dataset.DataExtent * 1.15)
		g.line(st, origin, tip, 1.2, withAlpha(colMuted, 0.6))
		if hidden > 0.85 {
			continue // pointing almost straight into w: the label would sit on the centre
		}
		g.text(st, name+"  "+shorten(d.Columns[c], 24), g.fonts.small, tip.x+5*s, tip.y-8*s, withAlpha(colInk, 0.9-0.55*hidden), text.AlignStart)
	}

	pts := g.dataPts[:0]
	for row := range d.Raw {
		p, ok := d.Point(row, g.dataCols)
		if !ok {
			continue
		}
		v := geom.Rotate(p, g.angle)
		q := cam(geom.Vec3{v[0], v[1], v[2]})
		in := g.mode != ModeSlice || math.Abs(v[3]-g.slice) <= g.slab
		pts = append(pts, dataPt{row, q.x, q.y, q.z, v[3], q.f, in})
	}
	sort.Slice(pts, func(i, j int) bool { return pts[i].z < pts[j].z })
	for _, p := range pts {
		c := g.rowColor(p.row)
		r, a := 3.6*p.f, 0.88
		if !p.in {
			r, a = 2.2*p.f, 0.08
		}
		g.vDrawFilledCircle(st, float32(p.x), float32(p.y), float32(r*s), withAlpha(c, a), true)
	}
	g.dataPts = pts
}

func (g *Game) drawDataTooltip(dst *ebiten.Image, sw, sh, oy float64) {
	row := g.hover
	if row < 0 {
		row = g.pinned
	}
	if row < 0 {
		return
	}
	var pt *dataPt
	for i := range g.dataPts {
		if g.dataPts[i].row == row {
			pt = &g.dataPts[i]
		}
	}
	if pt == nil {
		return
	}
	s := g.scale
	px, py := pt.x, pt.y+oy
	g.vStrokeCircle(dst, float32(px), float32(py), float32(8*s), float32(2*s), colInk, true)

	d := g.data
	type kv struct{ k, v string }
	var rows []kv
	for c, name := range d.Columns {
		if c >= 10 {
			rows = append(rows, kv{fmt.Sprintf("+%d more", len(d.Columns)-10), ""})
			break
		}
		v := strings.TrimSpace(d.Raw[row][c])
		if v == "" {
			v = "—"
		}
		rows = append(rows, kv{shorten(name, 22), shorten(v, 22)})
	}
	f, fh := g.fonts.small, g.fonts.heading
	lh := f.size * 1.6
	kw, vw := 0.0, 0.0
	for _, r := range rows {
		kw = math.Max(kw, advance(r.k, f))
		vw = math.Max(vw, advance(r.v, f))
	}
	title := fmt.Sprintf("Row %d", row+1)
	footer := ""
	if row == g.pinned {
		footer = "Pinned · click empty space to unpin"
	}
	bw := math.Max(kw+vw+40*s, math.Max(advance(title, fh), advance(footer, g.fonts.label))+28*s)
	bh := 44*s + float64(len(rows))*lh + 10*s
	if footer != "" {
		bh += 22 * s
	}
	x, y := px+16*s, py-bh/2
	if x+bw > sw-8*s {
		x = px - 16*s - bw
	}
	y = clamp(y, oy+8*s, oy+sh-bh-8*s)
	g.card(dst, x, y, bw, bh, 8*s, colRaised)
	g.vDrawFilledCircle(dst, float32(x+18*s), float32(y+22*s), float32(5*s), g.rowColor(row), true)
	g.text(dst, title, fh, x+30*s, y+12*s, colInk, text.AlignStart)
	for i, r := range rows {
		yy := y + 40*s + float64(i)*lh
		g.text(dst, r.k, f, x+14*s, yy, colMuted, text.AlignStart)
		g.text(dst, r.v, f, x+bw-14*s, yy, colInk, text.AlignEnd)
	}
	if footer != "" {
		g.text(dst, footer, g.fonts.label, x+14*s, y+bh-26*s, colAccent, text.AlignStart)
	}
}

// ---------- spacetime

func (g *Game) drawSpacetime(st *ebiten.Image, sw, sh float64) {
	sc := g.scenario()
	now := sc.TimeAt(g.slice)
	cam := g.camera(sw, sh)
	if g.mode == ModeSlice {
		g.drawSpaceAt(st, sc, now, cam)
		return
	}
	proj := func(v geom.Vec4) screenPt {
		r := geom.Rotate(v, g.angle)
		return cam(geom.Vec3{r[0], r[1], r[2]})
	}
	s := g.scale

	// Time axis.
	a, b := proj(geom.Vec4{0, 0, 0, -geom.Circumradius}), proj(geom.Vec4{0, 0, 0, geom.Circumradius * 1.08})
	g.line(st, a, b, 1.2, withAlpha(colMuted, 0.55))
	g.text(st, "time →", g.fonts.small, b.x+6*s, b.y-8*s, colMuted, text.AlignStart)

	// The present moment: all of space at time "now", drawn as a square in the plane of motion.
	ax := planeAxes(sc)
	corners := [][2]float64{{-1.6, -1.6}, {1.6, -1.6}, {1.6, 1.6}, {-1.6, 1.6}}
	for i := range corners {
		var p, q geom.Vec4
		p[ax[0]], p[ax[1]], p[3] = corners[i][0], corners[i][1], g.slice
		n := corners[(i+1)%4]
		q[ax[0]], q[ax[1]], q[3] = n[0], n[1], g.slice
		g.line(st, proj(p), proj(q), 1.2, withAlpha(colAccent, 0.35))
	}

	if c := sc.Cone; c != nil {
		ring := func(t, alpha, width float64) {
			r := c.Radius(t)
			if r <= 0 {
				return
			}
			const n = 72
			prev := proj(geom.Vec4{c.Origin[0] + r, c.Origin[1], c.Origin[2], sc.W(t)})
			for i := 1; i <= n; i++ {
				a := 2 * math.Pi * float64(i) / n
				cur := proj(geom.Vec4{c.Origin[0] + r*math.Cos(a), c.Origin[1], c.Origin[2] + r*math.Sin(a), sc.W(t)})
				g.line(st, prev, cur, width, withAlpha(colAccent, alpha))
				prev = cur
			}
		}
		for k := 1; k <= 8; k++ {
			ring(c.T0+(sc.T1-c.T0)*float64(k)/8, 0.2, 1)
		}
		apex := proj(geom.Vec4{c.Origin[0], c.Origin[1], c.Origin[2], sc.W(c.T0)})
		rEnd := c.Radius(sc.T1)
		for k := range 12 {
			a := 2 * math.Pi * float64(k) / 12
			end := proj(geom.Vec4{c.Origin[0] + rEnd*math.Cos(a), c.Origin[1], c.Origin[2] + rEnd*math.Sin(a), sc.W(sc.T1)})
			g.line(st, apex, end, 1, withAlpha(colAccent, 0.18))
		}
		ring(now, 0.95, 2.2)
	}

	// Worldlines: bright for the past, faint for the future.
	const n = 600
	for _, o := range sc.Objects {
		prev := proj(sc.Event(o, sc.T0))
		for i := 1; i <= n; i++ {
			t := sc.T0 + (sc.T1-sc.T0)*float64(i)/n
			cur := proj(sc.Event(o, t))
			alpha := 0.95
			if t > now {
				alpha = 0.28
			}
			g.line(st, prev, cur, 2.2, withAlpha(o.Color, alpha))
			prev = cur
		}
	}
	var placed [][4]float64
	for _, o := range sc.Objects {
		g.objectMarker(st, proj(sc.Event(o, now)), o, now, &placed)
	}
}

// drawSpaceAt shows ordinary 3D space at one moment: the slice of spacetime at time t.
func (g *Game) drawSpaceAt(st *ebiten.Image, sc *spacetime.Scenario, now float64, cam func(geom.Vec3) screenPt) {
	ax := planeAxes(sc)
	for i := -4; i <= 4; i++ { // floor grid in the plane of motion
		v := 1.6 * float64(i) / 4
		var a, b, c, d geom.Vec3
		a[ax[0]], a[ax[1]] = v, -1.6
		b[ax[0]], b[ax[1]] = v, 1.6
		c[ax[0]], c[ax[1]] = -1.6, v
		d[ax[0]], d[ax[1]] = 1.6, v
		g.line(st, cam(a), cam(b), 1, withAlpha(colLine, 0.9))
		g.line(st, cam(c), cam(d), 1, withAlpha(colLine, 0.9))
	}
	if c := sc.Cone; c != nil {
		if r := c.Radius(now); r > 0 {
			for plane := range 3 {
				const n = 72
				pt := func(a float64) geom.Vec3 {
					u, v := r*math.Cos(a), r*math.Sin(a)
					switch plane {
					case 0:
						return geom.Vec3{c.Origin[0] + u, c.Origin[1], c.Origin[2] + v}
					case 1:
						return geom.Vec3{c.Origin[0] + u, c.Origin[1] + v, c.Origin[2]}
					}
					return geom.Vec3{c.Origin[0], c.Origin[1] + u, c.Origin[2] + v}
				}
				prev := cam(pt(0))
				for i := 1; i <= n; i++ {
					cur := cam(pt(2 * math.Pi * float64(i) / n))
					g.line(st, prev, cur, 1.6, withAlpha(colAccent, 0.6))
					prev = cur
				}
			}
		}
	}
	trail := 0.12 * (sc.T1 - sc.T0)
	for _, o := range sc.Objects {
		const n = 60
		t0 := math.Max(sc.T0, now-trail)
		prev := cam(o.Pos(t0))
		for i := 1; i <= n; i++ {
			t := t0 + (now-t0)*float64(i)/n
			cur := cam(o.Pos(t))
			g.line(st, prev, cur, 2, withAlpha(o.Color, float64(i)/n*0.8))
			prev = cur
		}
	}
	var placed [][4]float64
	for _, o := range sc.Objects {
		g.objectMarker(st, cam(o.Pos(now)), o, now, &placed)
	}
}

// objectMarker draws an object's dot and label, moving the label down until it
// clears labels already placed this frame.
func (g *Game) objectMarker(st *ebiten.Image, p screenPt, o spacetime.WorldObject, t float64, placed *[][4]float64) {
	s := g.scale
	g.dot(st, p, 5.5, o.Color)
	g.vStrokeCircle(st, float32(p.x), float32(p.y), float32(5.5*s), float32(1.2*s), colBG, true)
	status := ""
	if o.Status != nil {
		status = o.Status(t)
	}
	w := math.Max(advance(o.Name, g.fonts.body), advance(status, g.fonts.small))
	h := 22 * s
	if status != "" {
		h = 40 * s
	}
	x, y := p.x+10*s, p.y-20*s
	for moved := true; moved; {
		moved = false
		for _, r := range *placed {
			if x < r[0]+r[2] && r[0] < x+w && y < r[1]+r[3] && r[1] < y+h {
				y, moved = r[1]+r[3]+2*s, true
			}
		}
	}
	*placed = append(*placed, [4]float64{x, y, w, h})
	g.text(st, o.Name, g.fonts.body, x, y, colInk, text.AlignStart)
	if status != "" {
		g.text(st, status, g.fonts.small, x, y+18*s, colMuted, text.AlignStart)
	}
}

// planeAxes is the pair of space axes the scenario's motion happens in.
func planeAxes(sc *spacetime.Scenario) [2]int {
	if sc.Angles == spacetime.TimeRight {
		return [2]int{1, 2} // x is turned into time, so show the y–z plane
	}
	return [2]int{0, 2}
}
