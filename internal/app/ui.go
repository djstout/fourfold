package app

import (
	"bytes"
	"fmt"
	"hash/fnv"
	"image/color"
	"log"
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"fourfold/internal/assets"
	"fourfold/internal/dataset"
	"fourfold/internal/geom"
	"fourfold/internal/spacetime"
)

type face struct {
	face text.Face
	size float64
}

type fontSet struct{ title, heading, body, btn, label, small *face }

func newFontSet(scale float64) *fontSet {
	src := func(ttf []byte) *text.GoTextFaceSource {
		s, err := text.NewGoTextFaceSource(bytes.NewReader(ttf))
		if err != nil {
			log.Fatal(err)
		}
		return s
	}
	reg, med, semi, mono := src(assets.SansRegular), src(assets.SansMedium), src(assets.SansSemiBold), src(assets.MonoRegular)
	mk := func(s *text.GoTextFaceSource, size float64) *face {
		return &face{&text.GoTextFace{Source: s, Size: size * scale}, size * scale}
	}
	return &fontSet{
		title:   mk(semi, 24),
		heading: mk(semi, 15),
		body:    mk(reg, 14),
		btn:     mk(med, 13),
		label:   mk(semi, 11),
		small:   mk(mono, 12),
	}
}

type widgetKind int

const (
	wButton  widgetKind = iota
	wLabel              // section heading with an optional value on the right
	wHeading            // semibold name
	wTitle              // large title
	wText               // muted body or mono text, may span several lines
	wBar                // horizontal gauge for a value in [-1, 1]
	wSlider             // draggable value in [0, 1]
	wCard               // large clickable card with a title and description
	wModal              // dimmed backdrop with a dialog
	wBox                // floating card behind overlay content
	wSegBG              // track behind a segmented control
	wSeg                // one option of a segmented control
	wSep                // thin divider
	wIcon               // a line icon
	wKey                // keyboard key cap
	wStat               // a number with a caption underneath
)

// Button variants.
const (
	vSecondary = iota // raised, outlined
	vPrimary          // filled with the accent colour
	vGhost            // no background until hovered
	vDanger           // recording in progress
)

type widget struct {
	kind       widgetKind
	x, y, w, h float64
	text       string
	right      string
	tip        string
	icon       string
	badge      string // short tag drawn before a button's label
	variant    int
	active     bool
	mono       bool // monospace small text
	alignEnd   bool // x is the right edge
	tint       bool // draw text in the w colour
	value      float64
	onClick    func()
	onChange   func(v float64) // sliders
}

func (w widget) contains(x, y float64) bool {
	return x >= w.x && x < w.x+w.w && y >= w.y && y < w.y+w.h
}

func (w widget) interactive() bool { return w.onClick != nil || w.onChange != nil }

// buildUI lays out the settings panel on the right. Update uses it for clicks and
// Draw paints it, so both always agree on where everything is.
func (g *Game) buildUI() []widget {
	if !g.showPanel || g.fonts == nil {
		g.panelContentH = 0
		return nil
	}
	s := g.scale
	pad, gap, bh := 20*s, 8*s, 32*s
	x0 := float64(g.w) - g.panelW() + pad
	iw := g.panelW() - 2*pad
	top := g.toolbarH()
	y := top + pad - g.panelScroll
	var ws []widget

	label := func(t, right string) {
		ws = append(ws, widget{kind: wLabel, x: x0, y: y, w: iw, h: 16 * s, text: t, right: right})
		y += 24 * s
	}
	row := func(items ...widget) { // equal-width buttons across the panel
		n := float64(len(items))
		bw := (iw - gap*(n-1)) / n
		for i, it := range items {
			it.kind, it.x, it.y, it.w, it.h = wButton, x0+float64(i)*(bw+gap), y, bw, bh
			room := bw - 20*s
			if it.icon != "" {
				room -= 22 * s
			}
			if it.badge != "" {
				room -= advance(it.badge, g.fonts.small) + 10*s
			}
			it.text = shortenWidth(it.text, g.fonts.btn, room)
			ws = append(ws, it)
		}
		y += bh + gap
	}
	segmented := func(opts ...widget) {
		ws = append(ws, widget{kind: wSegBG, x: x0, y: y, w: iw, h: bh})
		n := float64(len(opts))
		sw := (iw - 6*s) / n
		for i, o := range opts {
			o.kind, o.x, o.y, o.w, o.h = wSeg, x0+3*s+float64(i)*sw, y+3*s, sw, bh-6*s
			o.text = shortenWidth(o.text, g.fonts.btn, sw-10*s)
			ws = append(ws, o)
		}
		y += bh + gap
	}
	opt := func(t string, active bool, tip string, f func()) widget {
		return widget{text: t, active: active, tip: tip, onClick: f}
	}
	btn := func(t, icon string, variant int, active bool, tip string, f func()) widget {
		return widget{text: t, icon: icon, variant: variant, active: active, tip: tip, onClick: f}
	}
	slider := func(v float64, lo, hi, tip string, f func(float64)) {
		ws = append(ws, widget{kind: wSlider, x: x0, y: y, w: iw, h: 22 * s, value: clamp(v, 0, 1), tip: tip, onChange: f})
		y += 24 * s
		if lo != "" || hi != "" {
			ws = append(ws, widget{kind: wText, x: x0, y: y, text: lo, mono: true})
			ws = append(ws, widget{kind: wText, x: x0 + iw, y: y, text: hi, mono: true, alignEnd: true})
			y += 20 * s
		}
		y += 4 * s
	}
	para := func(t string) {
		txt := wrapText(t, g.fonts.body, iw)
		ws = append(ws, widget{kind: wText, x: x0, y: y, w: iw, text: txt})
		y += float64(strings.Count(txt, "\n")+1)*g.fonts.body.size*1.5 + 6*s
	}
	mono := func(t string) {
		txt := wrapText(t, g.fonts.small, iw)
		ws = append(ws, widget{kind: wText, x: x0, y: y, w: iw, text: txt, mono: true})
		y += float64(strings.Count(txt, "\n")+1)*g.fonts.small.size*1.5 + 8*s
	}
	section := func() {
		y += 8 * s
		ws = append(ws, widget{kind: wSep, x: x0 - pad, y: y, w: iw + 2*pad, h: s})
		y += 20 * s
	}
	viewControl := func(a, b, tipA, tipB string) {
		label("VIEW", "")
		segmented(opt(a, g.mode == ModeShadow, tipA, func() { g.mode = ModeShadow }),
			opt(b, g.mode == ModeSlice, tipB, func() { g.mode = ModeSlice }))
	}
	sweepButton := func(play, stop, tip string) {
		icon, t := "play", play
		if g.sweep {
			icon, t = "pause", stop
		}
		row(btn(t, icon, vSecondary, g.sweep, tip, g.toggleSweep))
	}
	sliceControl := func(name, value, lo, hi string) {
		label(name, value)
		slider((g.slice+geom.Circumradius)/(2*geom.Circumradius), lo, hi,
			"Drag to move the slice. You can also drag the marker on the gauge at the right of the picture.",
			func(v float64) { g.sweep, g.slice = false, -geom.Circumradius+v*2*geom.Circumradius })
	}

	switch g.scene {
	case ScenePolytope:
		label("SHAPE", g.shape.Schlafli)
		tips := map[geom.ShapeKind]string{
			geom.Cell5:     "The simplest 4D shape: 5 corners, all joined to each other. The 4D version of a tetrahedron.",
			geom.Tesseract: "The tesseract, or 4D cube: 8 cubes joined face to face.",
			geom.Cell16:    "The 4D version of an octahedron, made of 16 tetrahedra.",
			geom.Cell24:    "Made of 24 octahedra. It has no counterpart in 3D.",
		}
		var opts []widget
		for _, k := range geom.ShapeOrder {
			name := map[geom.ShapeKind]string{geom.Cell5: "5-cell", geom.Tesseract: "Tesseract", geom.Cell16: "16-cell", geom.Cell24: "24-cell"}[k]
			opts = append(opts, opt(name, g.shape.Kind == k, tips[k], func() { g.setShape(k) }))
		}
		segmented(opts...)
		stats := [][2]string{
			{fmt.Sprint(len(g.shape.Verts)), "corners"}, {fmt.Sprint(len(g.shape.Edges)), "edges"},
			{fmt.Sprint(len(g.shape.Faces)), "faces"}, {fmt.Sprint(g.shape.Cells), "cells"},
		}
		cw := iw / 4
		for i, st := range stats {
			ws = append(ws, widget{kind: wStat, x: x0 + float64(i)*cw, y: y + 2*s, w: cw, h: 40 * s, text: st[0], right: st[1]})
		}
		y += 48 * s
		section()
		viewControl("Shadow", "Slice",
			"Show the whole shape as a 3D shadow, like a lamp casting a cube's shadow on a wall",
			"Show only where the shape crosses our 3D space")
		if g.mode == ModeSlice {
			y += 4 * s
			sliceControl("SLICE POSITION", fmt.Sprintf("w = %+.2f", g.slice), "−w", "+w")
			sweepButton("Sweep through", "Stop sweep", "Move the slice back and forth automatically")
		} else {
			y += 4 * s
			label("4D PERSPECTIVE", "")
			slider((12-g.d4)/(12-2.3), "flat", "strong",
				"How close the imaginary 4D lamp is. Stronger makes the inner cube smaller, like holding a cube close to a lamp.",
				func(v float64) { g.d4 = 12 - v*(12-2.3) })
		}

	case SceneFractal:
		label("FRACTAL", JuliaPresets[g.juliaIdx].Name)
		morph, micon := "Morph", "play"
		if g.morph {
			morph, micon = "Stop", "pause"
		}
		row(btn("Previous", "", vSecondary, false, "Previous shape", func() { g.stepPreset(-1) }),
			btn("Next", "", vSecondary, false, "Next shape", func() { g.stepPreset(1) }))
		row(btn(morph, micon, vSecondary, g.morph, "Glide smoothly between all the shapes", g.toggleMorph))
		mono(g.juliaLabel())
		section()
		sliceControl("SLICE POSITION", fmt.Sprintf("w = %+.2f", g.slice), "−w", "+w")
		sweepButton("Sweep through", "Stop sweep", "Move the slice back and forth automatically")

	case SceneData:
		d := g.data
		label("DATASET", plural(len(d.Raw), "row"))
		segmented(opt("Iris flowers", d.Source == "sample:iris", "150 iris flowers: 4 measurements each, 3 species", func() { g.loadSampleData("iris") }),
			opt("Penguins", d.Source == "sample:penguins", "344 Antarctic penguins: 4 body measurements, 3 species", func() { g.loadSampleData("penguins") }))
		if !strings.HasPrefix(d.Source, "sample:") {
			ws = append(ws, widget{kind: wHeading, x: x0, y: y, w: iw, text: shortenWidth(d.Name, g.fonts.heading, iw)})
			y += g.fonts.heading.size*1.5 + 4*s
		}
		para("To use your own data, drag a CSV file onto the window.")
		section()
		label("AXES", "click to change")
		for k, name := range []string{"x", "y", "z", "w"} {
			col := "(none)"
			if c := g.dataCols[k]; c >= 0 {
				col = d.Columns[c]
			}
			tip := "Click to put a different column on this axis"
			if k == 3 {
				tip = "The hidden 4th axis. Turn through 4D, or use Slab, to see this column."
			}
			row(widget{text: col, badge: name, tip: tip, onClick: func() { g.cycleAxis(k) }})
		}
		colour := "none"
		if g.colorCol >= 0 {
			colour = d.Columns[g.colorCol]
		}
		row(widget{text: colour, badge: "colour", tip: "Click to colour the dots by a different column", onClick: g.cycleColour})
		tour, ticon := "Start grand tour", "play"
		if g.touring {
			tour, ticon = "Stop grand tour", "pause"
		}
		row(btn(tour, ticon, vPrimary, g.touring, "Slowly turn through every direction in 4D. Watch for views where the groups separate.", g.toggleTour))
		section()
		viewControl("All rows", "Slab", "Show every row", "Show only rows with a similar value of the 4th column")
		if g.mode == ModeSlice {
			y += 4 * s
			sliceControl("SLAB POSITION", "", "low", "high")
			label("SLAB THICKNESS", fmt.Sprintf("±%.2f", g.slab))
			slider((g.slab-0.05)/(1.5-0.05), "", "", "How wide a range of the 4th column to include",
				func(v float64) { g.slab = 0.05 + v*(1.5-0.05) })
			sweepButton("Sweep through", "Stop sweep", "Move the slab back and forth automatically")
		}

	case SceneSpacetime:
		sc := g.scenario()
		label("EXAMPLE", fmt.Sprintf("%d of %d", g.scenarioIdx+1, len(spacetime.Scenarios)))
		ws = append(ws, widget{kind: wHeading, x: x0, y: y, w: iw, text: sc.Name})
		y += g.fonts.heading.size*1.5 + 6*s
		para(sc.Blurb)
		row(btn("Previous", "", vSecondary, false, "Previous example", func() { g.stepScenario(-1) }),
			btn("Next", "", vSecondary, false, "Next example", func() { g.stepScenario(1) }))
		section()
		viewControl("Spacetime", "One moment",
			"Every moment at once: each object's history is a line",
			"Ordinary 3D space at one moment, like a normal animation")
		y += 4 * s
		label("TIME", fmt.Sprintf("t = %s %s", fmtNum(sc.TimeAt(g.slice)), sc.Unit))
		slider((g.slice+geom.Circumradius)/(2*geom.Circumradius), fmtNum(sc.T0), fmtNum(sc.T1)+" "+sc.Unit,
			"Drag to move through time", func(v float64) { g.sweep, g.slice = false, -geom.Circumradius+v*2*geom.Circumradius })
		play, picon := "Play", "play"
		if g.sweep {
			play, picon = "Pause", "pause"
		}
		row(btn(play, picon, vPrimary, g.sweep, "Move time forward", g.toggleSweep))
	}
	section()

	label("MOTION", fmt.Sprintf("speed ×%.1f", g.speedMul))
	slider(g.speedMul/3, "", "", "How fast it turns", func(v float64) { g.speedMul = v * 3 })
	spin, sicon := "Pause spin", "pause"
	if !g.playing {
		spin, sicon = "Resume spin", "play"
	}
	row(btn(spin, sicon, vSecondary, !g.playing, "Stop or restart the turning", func() { g.playing = !g.playing }),
		btn("Reset view", "", vSecondary, false, "Put the camera and rotation back to the start", g.reset))
	y += 4 * s
	label("DRAGGING TURNS", "")
	segmented(opt("The camera", !g.drag4D, "Dragging moves your viewpoint around, as in any 3D viewer", func() { g.drag4D = false }),
		opt("The object in 4D", g.drag4D, "Dragging turns the object through the 4th dimension (same as Shift-drag)", func() { g.drag4D = true }))
	adv := "Show rotation planes"
	if g.showAdvanced {
		adv = "Hide rotation planes"
	}
	row(btn(adv, "", vGhost, false, "Fine control over each of the six ways a 4D object can turn", func() { g.showAdvanced = !g.showAdvanced }))
	if g.showAdvanced {
		mono("In 4D an object turns in a plane, not around an axis. XY, XZ and YZ turn it like a 3D object. XW, YW and ZW turn it through the 4th dimension.")
		sb := 26 * s
		for i, pl := range geom.Planes {
			ws = append(ws, widget{kind: wText, x: x0, y: y + 5*s, w: 30 * s, text: pl.Name, tint: i >= 3, mono: true})
			ws = append(ws, widget{kind: wButton, x: x0 + 34*s, y: y, w: sb, h: sb, text: "−", tip: "Turn slower or backwards in the " + pl.Name + " plane", onClick: func() { g.nudgeSpeed(i, -0.05) }})
			ws = append(ws, widget{kind: wBar, x: x0 + 34*s + sb + gap, y: y + 10*s, w: iw - 34*s - 2*(sb+gap) - 46*s, h: 6 * s, value: g.speed[i]})
			ws = append(ws, widget{kind: wButton, x: x0 + iw - sb - 46*s, y: y, w: sb, h: sb, text: "+", tip: "Turn faster in the " + pl.Name + " plane", onClick: func() { g.nudgeSpeed(i, 0.05) }})
			ws = append(ws, widget{kind: wText, x: x0 + iw, y: y + 5*s, text: fmt.Sprintf("%+.2f", g.speed[i]), mono: true, alignEnd: true})
			y += sb + 4*s
		}
		row(btn("Stop all planes", "", vSecondary, false, "Set every plane's speed to zero", func() { g.speed, g.touring = [6]float64{}, false }))
	}

	g.panelContentH = y + g.panelScroll + pad - top
	g.panelScroll = clamp(g.panelScroll, 0, math.Max(0, g.panelContentH-(float64(g.h)-top)))
	return ws
}

func columnName(d *dataset.Dataset, c int) string {
	if c < 0 {
		return ""
	}
	return d.Columns[c]
}

// drawPanel paints the settings panel. It is cached in its own image and redrawn
// only when something in it changes (a value, the hovered control, scrolling).
func (g *Game) drawPanel(dst *ebiten.Image) {
	top := g.toolbarH()
	pw, ph := int(g.panelW()), int(float64(g.h)-top)
	if pw < 1 || ph < 1 {
		return
	}
	if g.panelImg == nil || g.panelImg.Bounds().Dx() != pw || g.panelImg.Bounds().Dy() != ph {
		if g.panelImg != nil {
			g.panelImg.Deallocate()
		}
		g.panelImg, g.panelSig = ebiten.NewImage(pw, ph), 0
	}
	ox := float64(g.w) - g.panelW()
	if sig := g.panelSignature(); sig != g.panelSig {
		g.panelSig = sig
		g.panelImg.Fill(colPanel)
		g.vDrawFilledRect(g.panelImg, 0, 0, float32(g.scale), float32(ph), colLine, false)
		g.drawWidgets(g.panelImg, g.ui, ox, top)
	}
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(ox, top)
	dst.DrawImage(g.panelImg, op)
}

// panelSignature summarises everything that affects how the panel looks.
func (g *Game) panelSignature() uint64 {
	h := fnv.New64a()
	mx, my := ebiten.CursorPosition()
	hovered := -1
	for i, w := range g.ui {
		if w.interactive() && w.contains(float64(mx), float64(my)) {
			hovered = i
		}
	}
	fmt.Fprintf(h, "%d %d %.2f %d|", g.w, g.h, g.panelScroll, hovered)
	for _, w := range g.ui {
		fmt.Fprintf(h, "%d %.1f %.1f %s %s %s %t %.4f;", w.kind, w.x, w.y, w.text, w.right, w.badge, w.active, w.value)
	}
	return h.Sum64() | 1
}

// drawWidgets paints widgets. (ox, oy) is subtracted from their positions so
// panel widgets can be drawn into the panel's own image.
func (g *Game) drawWidgets(dst *ebiten.Image, ws []widget, offset ...float64) {
	ox, oy := 0.0, 0.0
	if len(offset) == 2 {
		ox, oy = offset[0], offset[1]
	}
	g.flushAll()
	defer g.flushAll()
	s := g.scale
	mx, my := ebiten.CursorPosition()
	fx, fy := float64(mx), float64(my)
	r := 6 * s
	for _, w := range ws {
		hover := w.interactive() && w.contains(fx, fy)
		w.x -= ox
		w.y -= oy
		switch w.kind {
		case wModal:
			g.vDrawFilledRect(dst, 0, 0, float32(g.w), float32(g.h), withAlpha(colBG, 0.72), false)
			g.card(dst, w.x, w.y, w.w, w.h, 14*s, colPanel)
		case wBox:
			g.card(dst, w.x, w.y, w.w, w.h, 10*s, withAlpha(colPanel, 0.96))
		case wSep:
			g.vDrawFilledRect(dst, float32(w.x), float32(w.y), float32(w.w), float32(w.h), colLine, false)
		case wTitle:
			g.text(dst, w.text, g.fonts.title, w.x, w.y, colInk, text.AlignStart)
		case wLabel:
			g.text(dst, w.text, g.fonts.label, w.x, w.y, colSubtle, text.AlignStart)
			if w.right != "" {
				g.text(dst, w.right, g.fonts.small, w.x+w.w, w.y-1*s, colMuted, text.AlignEnd)
			}
		case wHeading:
			g.text(dst, w.text, g.fonts.heading, w.x, w.y, colInk, text.AlignStart)
		case wText:
			f, c, align := g.fonts.body, colMuted, text.AlignStart
			if w.mono {
				f = g.fonts.small
			}
			if w.tint {
				c = colWPos
			}
			if w.alignEnd {
				align = text.AlignEnd
			}
			g.text(dst, w.text, f, w.x, w.y, c, align)
		case wIcon:
			g.icon(dst, w.icon, w.x+w.w/2, w.y+w.h/2, w.w, colInk)
		case wStat:
			g.text(dst, w.text, g.fonts.heading, w.x, w.y, colInk, text.AlignStart)
			g.text(dst, w.right, g.fonts.small, w.x, w.y+22*s, colSubtle, text.AlignStart)
		case wKey:
			g.rrect(dst, w.x, w.y, w.w, w.h, 5*s, colRaised)
			g.rrectStroke(dst, w.x, w.y, w.w, w.h, 5*s, s, colLine)
			g.textCentered(dst, w.text, g.fonts.small, w.x+w.w/2, w.y+w.h/2, colInk)
		case wBar:
			cx := w.x + w.w/2
			g.rrect(dst, w.x, w.y, w.w, w.h, w.h/2, colLine)
			fill := w.value * w.w / 2
			left := cx
			if fill < 0 {
				left, fill = cx+fill, -fill
			}
			if fill > 0 {
				g.rrect(dst, left, w.y, fill, w.h, w.h/2, colAccent)
			}
			g.vStrokeLine(dst, float32(cx), float32(w.y-3*s), float32(cx), float32(w.y+w.h+3*s), float32(s), colMuted, true)
		case wSlider:
			cy := w.y + w.h/2
			kr := 8 * s
			x0, x1 := w.x+kr, w.x+w.w-kr
			kx := x0 + (x1-x0)*w.value
			g.rrect(dst, x0, cy-2*s, x1-x0, 4*s, 2*s, colLine)
			g.rrect(dst, x0, cy-2*s, kx-x0, 4*s, 2*s, colAccent)
			if hover || (g.activeSlider != nil && g.activeSlider.y == w.y+oy && g.activeSlider.x == w.x+ox) {
				g.vDrawFilledCircle(dst, float32(kx), float32(cy), float32(kr*1.8), withAlpha(colAccent, 0.18), true)
			}
			g.vDrawFilledCircle(dst, float32(kx), float32(cy), float32(kr), colInk, true)
			g.vStrokeCircle(dst, float32(kx), float32(cy), float32(kr), float32(1.5*s), colAccent, true)
		case wSegBG:
			g.rrect(dst, w.x, w.y, w.w, w.h, r+2*s, colBG)
			g.rrectStroke(dst, w.x, w.y, w.w, w.h, r+2*s, s, colLine)
		case wSeg:
			c := colMuted
			if w.active {
				g.rrect(dst, w.x, w.y, w.w, w.h, r, colSelected)
				c = colInk
			} else if hover {
				g.rrect(dst, w.x, w.y, w.w, w.h, r, withAlpha(colHover, 0.7))
				c = colInk
			}
			g.textCentered(dst, w.text, g.fonts.btn, w.x+w.w/2, w.y+w.h/2, c)
		case wCard:
			fill := colRaised
			if hover {
				fill = colHover
			}
			g.rrect(dst, w.x, w.y, w.w, w.h, 10*s, fill)
			border := colLine
			if hover {
				border = colAccent
			}
			g.rrectStroke(dst, w.x, w.y, w.w, w.h, 10*s, 1.5*s, border)
			g.text(dst, w.text, g.fonts.heading, w.x+16*s, w.y+14*s, colInk, text.AlignStart)
			g.text(dst, wrapText(w.right, g.fonts.body, w.w-32*s), g.fonts.body, w.x+16*s, w.y+40*s, colMuted, text.AlignStart)
		case wButton:
			var fill, border, fg color.Color = colRaised, colLine, colInk
			switch {
			case w.variant == vDanger:
				fill, border, fg = withAlpha(colRec, 0.16), withAlpha(colRec, 0.6), colRec
			case w.variant == vPrimary || w.active:
				fill, border, fg = colAccent, colAccent, colOnAccent
				if w.variant != vPrimary { // a toggled secondary button
					fill, border, fg = colSelected, colAccent, colInk
				}
			case w.variant == vGhost:
				fill, border = color.Transparent, color.Transparent
				if hover {
					fill = colHover
				}
			default:
				if hover {
					fill = colHover
				}
			}
			if hover && w.variant == vPrimary {
				fill = withAlpha(colAccent, 0.88)
			}
			g.rrect(dst, w.x, w.y, w.w, w.h, r, fill)
			if border != color.Transparent {
				g.rrectStroke(dst, w.x+0.5*s, w.y+0.5*s, w.w-s, w.h-s, r, s, border)
			}
			// Content: optional icon and badge, then the label, centred as a group.
			cw := advance(w.text, g.fonts.btn)
			if w.icon != "" {
				cw += 16 * s
				if w.text != "" {
					cw += 8 * s
				}
			}
			cx := w.x + (w.w-cw)/2
			if w.badge != "" {
				cx = w.x + 12*s
				g.textV(dst, w.badge, g.fonts.small, cx, w.y+w.h/2, colAccent, text.AlignStart)
				cx += advance(w.badge, g.fonts.small) + 10*s
			}
			if w.icon != "" {
				ic := fg
				if w.icon == "record" && w.variant != vDanger {
					ic = colRec
				}
				g.icon(dst, w.icon, cx+8*s, w.y+w.h/2, 16*s, ic)
				cx += 16 * s
				if w.text != "" {
					cx += 8 * s
				}
			}
			g.textV(dst, w.text, g.fonts.btn, cx, w.y+w.h/2, fg, text.AlignStart)
		}
	}
}
