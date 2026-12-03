package main

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// Palette: a cool, slightly blue dark theme. The two w colours run from
// cyan (kata, −w) to magenta (ana, +w).
var (
	colBG       = color.NRGBA{0x09, 0x0b, 0x11, 0xff} // stage edges
	colStageMid = color.NRGBA{0x13, 0x17, 0x24, 0xff} // stage centre
	colChrome   = color.NRGBA{0x0d, 0x10, 0x18, 0xff} // toolbar and status bar
	colPanel    = color.NRGBA{0x11, 0x14, 0x1f, 0xff}
	colRaised   = color.NRGBA{0x1a, 0x1f, 0x2d, 0xff} // buttons
	colHover    = color.NRGBA{0x24, 0x2a, 0x3c, 0xff}
	colSelected = color.NRGBA{0x2c, 0x34, 0x55, 0xff}
	colLine     = color.NRGBA{0x23, 0x28, 0x39, 0xff}
	colInk      = color.NRGBA{0xe8, 0xeb, 0xf4, 0xff}
	colMuted    = color.NRGBA{0x8c, 0x93, 0xab, 0xff}
	colSubtle   = color.NRGBA{0x5c, 0x63, 0x7a, 0xff}
	colAccent   = color.NRGBA{0x8e, 0x9c, 0xff, 0xff}
	colOnAccent = color.NRGBA{0x0b, 0x0d, 0x18, 0xff}
	colWNeg     = color.NRGBA{0x3c, 0xd2, 0xf2, 0xff}
	colWPos     = color.NRGBA{0xff, 0x5d, 0x90, 0xff}
	colRec      = color.NRGBA{0xff, 0x55, 0x55, 0xff}
)

// Layout sizes in logical pixels.
const (
	toolbarHeight = 52.0
	statusHeight  = 28.0
)

func (g *Game) toolbarH() float64 { return toolbarHeight * g.scale }
func (g *Game) statusH() float64  { return statusHeight * g.scale }

// stageRect is where the 4D picture is drawn, in window pixels.
func (g *Game) stageRect() (x, y, w, h float64) {
	return 0, g.toolbarH(), math.Max(1, float64(g.w)-g.panelW()), math.Max(1, float64(g.h)-g.toolbarH()-g.statusH())
}

func roundRectPath(p *vector.Path, x, y, w, h, r float64) {
	r = math.Min(r, math.Min(w, h)/2)
	X, Y, W, H, R := float32(x), float32(y), float32(w), float32(h), float32(r)
	p.MoveTo(X+R, Y)
	p.LineTo(X+W-R, Y)
	p.ArcTo(X+W, Y, X+W, Y+R, R)
	p.LineTo(X+W, Y+H-R)
	p.ArcTo(X+W, Y+H, X+W-R, Y+H, R)
	p.LineTo(X+R, Y+H)
	p.ArcTo(X, Y+H, X, Y+H-R, R)
	p.LineTo(X, Y+R)
	p.ArcTo(X, Y, X+R, Y, R)
	p.Close()
}

func (b *shapeBatch) roundRect(x, y, w, h, r float64, c color.Color) {
	roundRectPath(&b.path, x, y, w, h, r)
	b.add(c, 0)
}

func (b *shapeBatch) roundRectStroke(x, y, w, h, r, sw float64, c color.Color) {
	roundRectPath(&b.path, x, y, w, h, r)
	b.add(c, sw)
}

// rrect fills a rounded rectangle; rrectStroke outlines one.
func (g *Game) rrect(dst *ebiten.Image, x, y, w, h, r float64, c color.Color) {
	g.bat.target(dst)
	g.bat.roundRect(x, y, w, h, r, c)
}

func (g *Game) rrectStroke(dst *ebiten.Image, x, y, w, h, r, sw float64, c color.Color) {
	g.bat.target(dst)
	g.bat.roundRectStroke(x, y, w, h, r, sw, c)
}

// card draws a raised rounded panel with a soft shadow.
func (g *Game) card(dst *ebiten.Image, x, y, w, h, r float64, fill color.Color) {
	s := g.scale
	for i, a := range []float64{0.18, 0.1, 0.05} {
		o := float64(i+1) * 3 * s
		g.rrect(dst, x-o/2, y+o/2, w+o, h+o, r+o/2, withAlpha(color.NRGBA{0, 0, 0, 0xff}, a))
	}
	g.rrect(dst, x, y, w, h, r, fill)
	g.rrectStroke(dst, x+0.5*s, y+0.5*s, w-s, h-s, r, s, colLine)
}

// icon draws a small line icon centred at (cx, cy) with size u.
func (g *Game) icon(dst *ebiten.Image, name string, cx, cy, u float64, c color.Color) {
	g.bat.target(dst)
	b := &g.bat
	lw := math.Max(1.4*g.scale, u*0.11)
	switch name {
	case "camera":
		b.roundRectStroke(cx-u*0.5, cy-u*0.3, u, u*0.68, u*0.12, lw, c)
		b.ring(cx, cy+u*0.04, u*0.18, lw, c)
		b.line(cx-u*0.18, cy-u*0.3, cx-u*0.1, cy-u*0.44, lw, c)
		b.line(cx-u*0.1, cy-u*0.44, cx+u*0.1, cy-u*0.44, lw, c)
		b.line(cx+u*0.1, cy-u*0.44, cx+u*0.18, cy-u*0.3, lw, c)
	case "record":
		b.circle(cx, cy, u*0.3, c)
	case "stop":
		b.roundRect(cx-u*0.26, cy-u*0.26, u*0.52, u*0.52, u*0.08, c)
	case "frames":
		b.roundRectStroke(cx-u*0.5, cy-u*0.34, u, u*0.68, u*0.1, lw, c)
		for _, x := range []float64{-0.3, 0, 0.3} {
			b.line(cx+u*x, cy-u*0.34, cx+u*x, cy+u*0.34, lw*0.7, c)
		}
	case "save":
		b.line(cx, cy-u*0.45, cx, cy+u*0.12, lw, c)
		b.line(cx-u*0.22, cy-u*0.1, cx, cy+u*0.12, lw, c)
		b.line(cx+u*0.22, cy-u*0.1, cx, cy+u*0.12, lw, c)
		b.line(cx-u*0.45, cy+u*0.1, cx-u*0.45, cy+u*0.42, lw, c)
		b.line(cx-u*0.45, cy+u*0.42, cx+u*0.45, cy+u*0.42, lw, c)
		b.line(cx+u*0.45, cy+u*0.42, cx+u*0.45, cy+u*0.1, lw, c)
	case "help":
		b.ring(cx, cy, u*0.45, lw, c)
		g.textCentered(dst, "?", g.fonts.btn, cx, cy-0.5*g.scale, c)
	case "play":
		b.path.MoveTo(float32(cx-u*0.22), float32(cy-u*0.32))
		b.path.LineTo(float32(cx+u*0.32), float32(cy))
		b.path.LineTo(float32(cx-u*0.22), float32(cy+u*0.32))
		b.path.Close()
		b.add(c, 0)
	case "pause":
		b.roundRect(cx-u*0.26, cy-u*0.3, u*0.18, u*0.6, u*0.04, c)
		b.roundRect(cx+u*0.08, cy-u*0.3, u*0.18, u*0.6, u*0.04, c)
	case "close":
		b.line(cx-u*0.28, cy-u*0.28, cx+u*0.28, cy+u*0.28, lw, c)
		b.line(cx+u*0.28, cy-u*0.28, cx-u*0.28, cy+u*0.28, lw, c)
	case "logo":
		g.drawLogo(dst, cx, cy, u)
	}
}

// drawLogo draws the app mark: a small tesseract shadow, an inner and an outer square joined at the corners.
func (g *Game) drawLogo(dst *ebiten.Image, cx, cy, u float64) {
	b := &g.bat
	lw := math.Max(1.3*g.scale, u*0.075)
	o, i := u*0.48, u*0.22
	sq := func(r float64, c color.Color) {
		b.line(cx-r, cy-r, cx+r, cy-r, lw, c)
		b.line(cx+r, cy-r, cx+r, cy+r, lw, c)
		b.line(cx+r, cy+r, cx-r, cy+r, lw, c)
		b.line(cx-r, cy+r, cx-r, cy-r, lw, c)
	}
	for _, d := range [][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
		b.line(cx+d[0]*i, cy+d[1]*i, cx+d[0]*o, cy+d[1]*o, lw, withAlpha(colAccent, 0.9))
	}
	sq(o, colWPos)
	sq(i, colWNeg)
}
