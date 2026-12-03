package app

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"fourfold/internal/geom"
)

// ---------- stage background

// drawStageBackground paints a soft radial falloff, lighter in the middle,
// so the 4D content sits in a gentle pool of light.
func (g *Game) drawStageBackground(st *ebiten.Image) {
	b := st.Bounds()
	if g.bgImg == nil || g.bgImg.Bounds() != b {
		if g.bgImg != nil {
			g.bgImg.Deallocate()
		}
		w, h := b.Dx(), b.Dy()
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		cx, cy := float64(w)*0.48, float64(h)*0.5
		rmax := math.Hypot(float64(w)*0.62, float64(h)*0.62)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				t := clamp(math.Hypot(float64(x)-cx, float64(y)-cy)/rmax, 0, 1)
				t = t * t * (3 - 2*t)
				l := func(a, b uint8) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*t + 0.5) }
				i := img.PixOffset(x, y)
				img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = l(colStageMid.R, colBG.R), l(colStageMid.G, colBG.G), l(colStageMid.B, colBG.B), 0xff
			}
		}
		g.bgImg = ebiten.NewImageFromImage(img)
	}
	st.DrawImage(g.bgImg, nil)
}

// ---------- heading over the stage

func (g *Game) sceneLabel() string {
	switch g.scene {
	case ScenePolytope:
		if g.mode == ModeSlice {
			return "4D SHAPES · SLICE"
		}
		return "4D SHAPES · SHADOW"
	case SceneFractal:
		return "4D FRACTAL · SLICE"
	case SceneData:
		if g.mode == ModeSlice {
			return "4D DATA · SLAB"
		}
		return "4D DATA · ALL ROWS"
	case SceneSpacetime:
		if g.mode == ModeSlice {
			return "SPACETIME · ONE MOMENT"
		}
		return "SPACETIME · WORLDLINES"
	}
	return ""
}

func (g *Game) drawHUD(st *ebiten.Image) {
	s := g.scale
	var title, sub string
	switch g.scene {
	case ScenePolytope:
		title = g.shape.Name
		sub = "The 3D shadow of a 4D shape, seen in perspective"
		if g.mode == ModeSlice {
			sub = fmt.Sprintf("Where the shape crosses our 3D space at w = %+.2f", g.slice)
		}
	case SceneFractal:
		title = "Quaternion Julia set"
		sub = fmt.Sprintf("%s · a 3D slice at w = %+.2f of the 4D set q → q² + c", JuliaPresets[g.juliaIdx].Name, g.slice)
		if g.fr.err != nil {
			sub = "The fractal shader failed to compile: " + g.fr.err.Error()
		}
	case SceneData:
		title = g.data.Name
		sub = fmt.Sprintf("%s plotted in four dimensions · hover a dot to read its row", plural(len(g.dataPts), "row"))
		if g.mode == ModeSlice {
			shown := 0
			for _, p := range g.dataPts {
				if p.in {
					shown++
				}
			}
			sub = fmt.Sprintf("%d of %d rows where %s is near the slab", shown, len(g.dataPts), shorten(columnName(g.data, g.dataCols[3]), 24))
		}
	case SceneSpacetime:
		sc := g.scenario()
		title = sc.Name
		sub = "Each line is one object's whole history; the dots mark the present"
		if g.mode == ModeSlice {
			sub = fmt.Sprintf("Ordinary space at t = %s %s", fmtNum(sc.TimeAt(g.slice)), sc.Unit)
		}
	}
	x := 24 * s
	g.text(st, g.sceneLabel(), g.fonts.label, x, 20*s, colAccent, text.AlignStart)
	g.text(st, title, g.fonts.title, x, 38*s, colInk, text.AlignStart)
	g.text(st, sub, g.fonts.body, x, 72*s, colMuted, text.AlignStart)
	if !g.playing {
		g.rrect(st, x, 100*s, 70*s, 22*s, 11*s, withAlpha(colAccent, 0.16))
		g.textCentered(st, "Paused", g.fonts.label, x+35*s, 111*s, colAccent)
	}
}

// statusInfo is the technical readout shown at the right of the status bar.
func (g *Game) statusInfo() string {
	switch g.scene {
	case ScenePolytope:
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, v := range g.rotatedVerts() {
			lo, hi = math.Min(lo, v[3]), math.Max(hi, v[3])
		}
		return fmt.Sprintf("%s  ·  corners span w %+.2f to %+.2f", g.shape.Schlafli, lo, hi)
	case SceneFractal:
		return g.juliaLabel()
	case SceneData:
		var axes []string
		for k, name := range []string{"x", "y", "z", "w"} {
			if c := g.dataCols[k]; c >= 0 {
				axes = append(axes, name+" "+shorten(g.data.Columns[c], 18))
			}
		}
		info := strings.Join(axes, "  ")
		if skipped := len(g.data.Raw) - len(g.dataPts); skipped > 0 {
			info += fmt.Sprintf("  ·  %d rows hidden (missing values)", skipped)
		}
		return info
	case SceneSpacetime:
		sc := g.scenario()
		return fmt.Sprintf("t = %s %s", fmtNum(sc.TimeAt(g.slice)), sc.Unit)
	}
	return ""
}

// ---------- w gauge

// gaugeGeom is where the w gauge sits on the stage: its x and its top and bottom y.
func (g *Game) gaugeGeom(sw, sh float64) (x, y0, y1 float64) {
	s := g.scale
	return sw - 44*s, 74 * s, sh - 64*s
}

// drawGauge is a ruler for the 4th axis: tick marks for the content and a marker for the slice or the present moment.
func (g *Game) drawGauge(st *ebiten.Image, sw, sh float64) {
	s := g.scale
	var ticks []tick
	marker := g.mode == ModeSlice
	band := 0.0
	heading, top, bot := "4TH DIMENSION", "+w", "−w"
	switch g.scene {
	case ScenePolytope:
		for _, v := range g.rotatedVerts() {
			ticks = append(ticks, tick{v[3], wColor(v[3], 1)})
		}
	case SceneFractal:
		marker = true
	case SceneData:
		heading = "4TH COLUMN"
		stride := max(1, len(g.dataPts)/400)
		for i := 0; i < len(g.dataPts); i += stride {
			p := g.dataPts[i]
			ticks = append(ticks, tick{p.w, withAlpha(g.rowColor(p.row), 0.5)})
		}
		if marker {
			band = g.slab
		}
	case SceneSpacetime:
		sc := g.scenario()
		marker = true
		heading = "TIME"
		top = fmtNum(sc.T1) + " " + sc.Unit
		bot = fmtNum(sc.T0)
	}

	x, y0, y1 := g.gaugeGeom(sw, sh)
	y := func(w float64) float64 { return y1 - (w+geom.Circumradius)/(2*geom.Circumradius)*(y1-y0) }
	g.text(st, heading, g.fonts.label, x+14*s, y0-40*s, colSubtle, text.AlignEnd)
	g.text(st, top, g.fonts.small, x+14*s, y0-22*s, colMuted, text.AlignEnd)
	g.text(st, bot, g.fonts.small, x+14*s, y1+8*s, colMuted, text.AlignEnd)
	g.rrect(st, x-1.5*s, y0, 3*s, y1-y0, 1.5*s, colLine)
	for i := 0; i <= 10; i++ { // ruler marks
		yy := y0 + (y1-y0)*float64(i)/10
		l := 4 * s
		if i%5 == 0 {
			l = 8 * s
		}
		g.vStrokeLine(st, float32(x+4*s), float32(yy), float32(x+4*s+l), float32(yy), float32(s), colSubtle, true)
	}
	if band > 0 {
		ya, yb := y(g.slice+band), y(g.slice-band)
		g.rrect(st, x-12*s, ya, 24*s, yb-ya, 4*s, withAlpha(colAccent, 0.16))
	}
	for _, t := range ticks {
		yy := y(t.w)
		g.vStrokeLine(st, float32(x-7*s), float32(yy), float32(x+7*s), float32(yy), float32(2*s), t.c, true)
	}
	if marker {
		yy := y(g.slice)
		name := "slice"
		switch g.scene {
		case SceneSpacetime:
			name = "now"
		case SceneData:
			name = "slab"
		}
		pw := advance(name, g.fonts.label) + 18*s
		g.vStrokeLine(st, float32(x-10*s), float32(yy), float32(x+12*s), float32(yy), float32(2.5*s), colAccent, true)
		g.rrect(st, x-14*s-pw, yy-10*s, pw, 20*s, 10*s, colAccent)
		g.textCentered(st, name, g.fonts.label, x-14*s-pw/2, yy, colOnAccent)
	} else if g.scene == ScenePolytope || g.scene == SceneData {
		g.text(st, "click to slice", g.fonts.small, x-14*s, (y0+y1)/2-8*s, colSubtle, text.AlignEnd)
	}
}

// ---------- legend

func (g *Game) drawLegend(st *ebiten.Image, sw, sh float64) {
	s := g.scale
	y := sh - 26*s
	type item struct {
		name string
		c    color.NRGBA
	}
	var items []item
	var gradLo, gradHi, caption string
	switch g.scene {
	case ScenePolytope, SceneFractal:
		caption, gradLo, gradHi = "COLOUR = POSITION IN THE 4TH DIMENSION", "−w", "+w"
	case SceneData:
		d, c := g.data, g.colorCol
		switch {
		case c < 0:
			return
		case d.Cats[c] != nil:
			caption = strings.ToUpper(shorten(d.Columns[c], 24))
			for i, name := range d.Cats[c] {
				items = append(items, item{name, catColors[i%len(catColors)]})
			}
		default:
			caption = strings.ToUpper(shorten(d.Columns[c], 24))
			gradLo, gradHi = fmtNum(d.Min[c]), fmtNum(d.Max[c])
		}
	case SceneSpacetime:
		sc := g.scenario()
		caption = "OBJECTS"
		for _, o := range sc.Objects {
			items = append(items, item{o.Name, o.Color})
		}
		if sc.Cone != nil {
			items = append(items, item{"light cone", colAccent})
		}
	}
	x := 24 * s
	g.text(st, caption, g.fonts.label, x, y-8*s, colSubtle, text.AlignStart)
	x += advance(caption, g.fonts.label) + 16*s
	if gradLo != "" {
		g.text(st, gradLo, g.fonts.small, x, y-9*s, colMuted, text.AlignStart)
		x += advance(gradLo, g.fonts.small) + 8*s
		x1 := math.Min(sw-160*s, x+220*s)
		const steps = 40
		for i := range steps {
			t0 := x + (x1-x)*float64(i)/steps
			t1 := x + (x1-x)*float64(i+1)/steps
			g.vDrawFilledRect(st, float32(t0), float32(y-2.5*s), float32(t1-t0+0.5), float32(5*s), gradient((float64(i)+0.5)/steps, 1), false)
		}
		g.text(st, gradHi, g.fonts.small, x1+8*s, y-9*s, colMuted, text.AlignStart)
		return
	}
	for _, it := range items {
		g.vDrawFilledCircle(st, float32(x+4*s), float32(y), float32(4.5*s), it.c, true)
		g.text(st, it.name, g.fonts.small, x+14*s, y-9*s, colInk, text.AlignStart)
		x += 14*s + advance(it.name, g.fonts.small) + 18*s
	}
}

// ---------- toolbar

// buildToolbar lays out the top bar: app name, the four modes as tabs, and actions.
func (g *Game) buildToolbar() []widget {
	if g.fonts == nil {
		return nil
	}
	s := g.scale
	th, W := g.toolbarH(), float64(g.w)
	var ws []widget
	ws = append(ws, widget{kind: wIcon, x: 18 * s, y: th/2 - 11*s, w: 22 * s, h: 22 * s, icon: "logo"})
	name := "Fourfold"
	ws = append(ws, widget{kind: wHeading, x: 50 * s, y: th/2 - 11*s, text: name})

	tabs := []struct {
		label, tip string
		scene      SceneKind
	}{
		{"4D shapes", "The tesseract and other regular 4D shapes", ScenePolytope},
		{"4D fractal", "A fractal made of 4D numbers (quaternions)", SceneFractal},
		{"4D data", "Plot a table with four measurements per row", SceneData},
		{"Spacetime", "Use time as the 4th dimension", SceneSpacetime},
	}
	bh := 32 * s
	ty := (th - bh) / 2
	x := 50*s + advance(name, g.fonts.heading) + 32*s
	start := x
	var segs []widget
	for _, t := range tabs {
		w := advance(t.label, g.fonts.btn) + 30*s
		segs = append(segs, widget{kind: wSeg, x: x + 3*s, y: ty + 3*s, w: w, h: bh - 6*s, text: t.label, tip: t.tip,
			active: g.scene == t.scene, onClick: func() { g.setScene(t.scene) }})
		x += w
	}
	ws = append(ws, widget{kind: wSegBG, x: start, y: ty, w: x - start + 6*s, h: bh})
	ws = append(ws, segs...)
	tabsEnd := x + 6*s

	type action struct {
		icon, label, tip string
		variant          int
		f                func()
	}
	gif := action{"record", "Record GIF", "Record an animated GIF of the picture (up to 15 seconds)", vGhost, func() { g.toggleRecording(RecGIF) }}
	frames := action{"frames", "Video frames", "Record numbered PNG frames at 30 fps, to make a video", vGhost, func() { g.toggleRecording(RecPNG) }}
	if g.rec != nil {
		secs := g.rec.Seconds(g.frame)
		stop := action{"stop", fmt.Sprintf("Stop  %d:%02d", int(secs)/60, int(secs)%60), "Stop recording and save the file", vDanger, nil}
		if g.rec.Kind == RecGIF {
			stop.f = gif.f
			gif = stop
		} else {
			stop.f = frames.f
			frames = stop
		}
	}
	actions := []action{
		{"camera", "Screenshot", "Save a picture of the view to the exports folder", vGhost, func() { g.saveShot = true }},
		gif, frames,
		{"save", "Save view", "Save this exact view to a file. Drop the file on the window later to return to it.", vGhost, g.saveScene},
		{"help", "Help", "Keyboard shortcuts and the introduction", vGhost, func() { g.showHelp = !g.showHelp }},
	}
	widths := make([]float64, len(actions))
	total := 0.0
	for i, a := range actions {
		widths[i] = 30*s + advance(a.label, g.fonts.btn) + 14*s
		total += widths[i] + 4*s
	}
	compact := tabsEnd+24*s+total > W-14*s
	ax := W - 14*s
	for i := len(actions) - 1; i >= 0; i-- {
		a := actions[i]
		w, label := widths[i], a.label
		if compact && a.variant != vDanger {
			w, label = 34*s, ""
		}
		ax -= w
		ws = append(ws, widget{kind: wButton, x: ax, y: ty, w: w, h: bh, text: label, icon: a.icon, tip: a.tip, variant: a.variant, onClick: a.f})
		ax -= 4 * s
	}
	return ws
}

func (g *Game) drawToolbar(dst *ebiten.Image) {
	s := g.scale
	th := g.toolbarH()
	g.vDrawFilledRect(dst, 0, 0, float32(g.w), float32(th), colChrome, false)
	g.vDrawFilledRect(dst, 0, float32(th-s), float32(g.w), float32(s), colLine, false)
	g.drawWidgets(dst, g.toolbar, 0)
}

// ---------- status bar

func (g *Game) drawStatusBar(dst *ebiten.Image) {
	s := g.scale
	_, _, sw, _ := g.stageRect()
	sh := g.statusH()
	y := float64(g.h) - sh
	g.vDrawFilledRect(dst, 0, float32(y), float32(sw), float32(sh), colChrome, false)
	g.vDrawFilledRect(dst, 0, float32(y), float32(sw), float32(s), colLine, false)
	f := g.fonts.small
	ty := y + sh/2

	right := g.statusInfo() + fmt.Sprintf("   %.0f fps", ebiten.ActualFPS())
	rw := advance(right, f)
	g.textV(dst, right, f, sw-14*s, ty, colSubtle, text.AlignEnd)

	left, c := mouseHint, colMuted
	if g.hasDragged {
		left = "Shift-drag turns through 4D  ·  I shows the explanation  ·  / lists every shortcut"
	}
	x := 14 * s
	if g.toastLeft > 0 && g.toast != "" {
		left, c = g.toast, colInk
		g.vDrawFilledCircle(dst, float32(x+3*s), float32(ty), float32(3.5*s), colAccent, true)
		x += 14 * s
	}
	g.textV(dst, shortenWidth(left, f, sw-rw-x-40*s), f, x, ty, c, text.AlignStart)
}

// ---------- help

var helpRows = [][2]string{
	{"Drag", "turn your viewpoint"},
	{"Shift-drag", "turn the object through 4D"},
	{"Right-drag", "turn the object through 4D"},
	{"Scroll", "zoom (scrolls the panel over it)"},
	{"Drag the gauge", "move the slice or the time"},
	{"1  2  3  4", "5-cell, tesseract, 16-cell, 24-cell"},
	{"5  6  7", "fractal, data, spacetime"},
	{"V", "switch between the two views"},
	{"↑  ↓", "move the slice or the time"},
	{"Enter", "sweep the slice or play time"},
	{"Space", "pause the spin"},
	{"R", "reset the view"},
	{"Q A  W S  E D", "XW, YW, ZW speed up / down"},
	{"0", "stop every rotation plane"},
	{"[  ]", "4D perspective or slab thickness"},
	{",  .", "previous / next preset or example"},
	{"M", "morph the fractal"},
	{"T", "grand tour of the data"},
	{"K", "switch what dragging turns"},
	{"I", "show or hide the explanation"},
	{"P", "screenshot"},
	{"G  /  Shift-G", "record a GIF / video frames"},
	{"Cmd-S  /  Ctrl-S", "save the view"},
	{"H  /  F", "hide the panel / fullscreen"},
}

// buildHelp lays out the shortcuts dialog as widgets so its buttons can be clicked.
func (g *Game) buildHelp() []widget {
	s := g.scale
	W, H := float64(g.w), float64(g.h)
	cols := 2
	if W < 900*s {
		cols = 1
	}
	perCol := (len(helpRows) + cols - 1) / cols
	lh := 30 * s
	colW := 380 * s
	pad := 28 * s
	cw := float64(cols)*colW + pad*2 + float64(cols-1)*24*s
	ch := pad + 34*s + 16*s + float64(perCol)*lh + 20*s + 34*s + pad
	x0, y0 := (W-cw)/2, math.Max(16*s, (H-ch)/2)
	ws := []widget{{kind: wModal, x: x0, y: y0, w: cw, h: ch}}
	ws = append(ws, widget{kind: wTitle, x: x0 + pad, y: y0 + pad - 4*s, text: "Keyboard and mouse"})
	for i, r := range helpRows {
		c, row := i/perCol, i%perCol
		x := x0 + pad + float64(c)*(colW+24*s)
		y := y0 + pad + 50*s + float64(row)*lh
		kw := advance(r[0], g.fonts.small) + 16*s
		ws = append(ws, widget{kind: wKey, x: x, y: y, w: kw, h: 22 * s, text: r[0]})
		ws = append(ws, widget{kind: wText, x: x + 150*s, y: y + 2*s, text: r[1]})
	}
	by := y0 + ch - pad - 34*s
	bw := 200 * s
	ws = append(ws,
		widget{kind: wButton, x: x0 + pad, y: by, w: bw, h: 34 * s, text: "Show the introduction", variant: vSecondary,
			onClick: func() { g.showHelp, g.showWelcome = false, true }},
		widget{kind: wButton, x: x0 + cw - pad - 120*s, y: by, w: 120 * s, h: 34 * s, text: "Close", variant: vPrimary,
			onClick: func() { g.showHelp = false }},
	)
	return ws
}

// ---------- text

type queuedText struct {
	dst     *ebiten.Image
	s       string
	f       *face
	x, y    float64
	c       color.Color
	align   text.Align
	vcenter bool
}

// text queues a label with its top at y. Queued labels are drawn on top of the
// batched shapes by flushAll; drawing them in between would force a slow
// anti-aliasing pass each time.
func (g *Game) text(dst *ebiten.Image, s string, f *face, x, y float64, c color.Color, align text.Align) {
	g.texts = append(g.texts, queuedText{dst, s, f, x, y, c, align, false})
}

// textV queues a label vertically centred on y.
func (g *Game) textV(dst *ebiten.Image, s string, f *face, x, y float64, c color.Color, align text.Align) {
	g.texts = append(g.texts, queuedText{dst, s, f, x, y, c, align, true})
}

// textCentered queues a label centred on (x, y).
func (g *Game) textCentered(dst *ebiten.Image, s string, f *face, x, y float64, c color.Color) {
	g.textV(dst, s, f, x, y, c, text.AlignCenter)
}

// flushAll draws pending shapes, then pending labels over them.
func (g *Game) flushAll() {
	g.bat.flush()
	for _, t := range g.texts {
		op := &text.DrawOptions{}
		op.GeoM.Translate(t.x, t.y)
		op.ColorScale.ScaleWithColor(t.c)
		op.PrimaryAlign = t.align
		if t.vcenter {
			op.SecondaryAlign = text.AlignCenter
		}
		op.LineSpacing = t.f.size * 1.5
		text.Draw(t.dst, t.s, t.f.face, op)
	}
	g.texts = g.texts[:0]
}

func shorten(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

type layoutKey struct {
	s    string
	f    *face
	maxW float64
}

// Measuring text runs the font shaper, which is too slow to repeat for every
// label on every frame, so measured, wrapped and shortened strings are remembered.
var (
	wrapCache    = map[layoutKey]string{}
	shortenCache = map[layoutKey]string{}
	advanceCache = map[layoutKey]float64{}
)

func advance(s string, f *face) float64 {
	k := layoutKey{s, f, 0}
	if v, ok := advanceCache[k]; ok {
		return v
	}
	v := text.Advance(s, f.face)
	if len(advanceCache) > 4096 {
		clear(advanceCache)
	}
	advanceCache[k] = v
	return v
}

// shortenWidth trims s with an ellipsis so it fits in maxW pixels.
func shortenWidth(s string, f *face, maxW float64) string {
	k := layoutKey{s, f, maxW}
	if v, ok := shortenCache[k]; ok {
		return v
	}
	v := s
	if text.Advance(s, f.face) > maxW {
		r := []rune(s)
		for len(r) > 1 && text.Advance(string(r)+"…", f.face) > maxW {
			r = r[:len(r)-1]
		}
		v = string(r) + "…"
	}
	if len(shortenCache) > 4096 {
		clear(shortenCache)
	}
	shortenCache[k] = v
	return v
}

// wrapText breaks s into lines no wider than maxW pixels.
func wrapText(s string, f *face, maxW float64) string {
	k := layoutKey{s, f, maxW}
	if v, ok := wrapCache[k]; ok {
		return v
	}
	var out []string
	line := ""
	for _, word := range strings.Fields(s) {
		try := word
		if line != "" {
			try = line + " " + word
		}
		if line != "" && text.Advance(try, f.face) > maxW {
			out = append(out, line)
			line = word
		} else {
			line = try
		}
	}
	if line != "" {
		out = append(out, line)
	}
	v := strings.Join(out, "\n")
	if len(wrapCache) > 1024 {
		clear(wrapCache)
	}
	wrapCache[k] = v
	return v
}

// fmtNum prints a number compactly: 365.25 → "365.25", 4 → "4", 3750 → "3750".
func fmtNum(v float64) string {
	if v == math.Trunc(v) && math.Abs(v) < 1e9 {
		return fmt.Sprintf("%.0f", v)
	}
	if math.Abs(v) >= 100 {
		return fmt.Sprintf("%.1f", v)
	}
	return fmt.Sprintf("%.2f", v)
}
