package main

import (
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// shapeBatch collects lines, dots and rectangles into one vertex buffer and
// draws them with a single anti-aliased call. Ebitengine renders every
// anti-aliased draw through its own offscreen pass, so drawing thousands of
// worldline segments or data points one by one is far too slow.
type shapeBatch struct {
	dst  *ebiten.Image
	vs   []ebiten.Vertex
	is   []uint16
	path vector.Path
}

var whitePixel *ebiten.Image

func white() *ebiten.Image {
	if whitePixel == nil {
		img := ebiten.NewImage(3, 3)
		img.Fill(color.White)
		whitePixel = img.SubImage(image.Rect(1, 1, 2, 2)).(*ebiten.Image)
	}
	return whitePixel
}

// target switches the batch to dst, drawing anything pending for the previous target.
func (b *shapeBatch) target(dst *ebiten.Image) {
	if b.dst != dst {
		b.flush()
		b.dst = dst
	}
}

func (b *shapeBatch) flush() {
	if b.dst != nil && len(b.is) > 0 {
		op := &ebiten.DrawTrianglesOptions{AntiAlias: true, ColorScaleMode: ebiten.ColorScaleModePremultipliedAlpha}
		b.dst.DrawTriangles(b.vs, b.is, white(), op)
	}
	b.vs, b.is = b.vs[:0], b.is[:0]
}

// add appends the current path (stroked or filled) in colour c.
func (b *shapeBatch) add(c color.Color, stroke float64) {
	if len(b.vs) > 60000 { // indices are 16-bit
		b.flush()
	}
	start := len(b.vs)
	if stroke > 0 {
		b.vs, b.is = b.path.AppendVerticesAndIndicesForStroke(b.vs, b.is, &vector.StrokeOptions{Width: float32(stroke)})
	} else {
		b.vs, b.is = b.path.AppendVerticesAndIndicesForFilling(b.vs, b.is)
	}
	r, g, bl, a := c.RGBA() // premultiplied
	for i := start; i < len(b.vs); i++ {
		v := &b.vs[i]
		v.SrcX, v.SrcY = 1, 1
		v.ColorR, v.ColorG, v.ColorB, v.ColorA = float32(r)/0xffff, float32(g)/0xffff, float32(bl)/0xffff, float32(a)/0xffff
	}
	b.path = vector.Path{}
}

func (b *shapeBatch) line(x0, y0, x1, y1, w float64, c color.Color) {
	b.path.MoveTo(float32(x0), float32(y0))
	b.path.LineTo(float32(x1), float32(y1))
	b.add(c, w)
}

func (b *shapeBatch) circle(cx, cy, r float64, c color.Color) {
	b.path.Arc(float32(cx), float32(cy), float32(r), 0, 2*math.Pi, vector.Clockwise)
	b.path.Close()
	b.add(c, 0)
}

func (b *shapeBatch) ring(cx, cy, r, w float64, c color.Color) {
	b.path.Arc(float32(cx), float32(cy), float32(r), 0, 2*math.Pi, vector.Clockwise)
	b.path.Close()
	b.add(c, w)
}

func (b *shapeBatch) rect(x, y, w, h float64, c color.Color) {
	b.path.MoveTo(float32(x), float32(y))
	b.path.LineTo(float32(x+w), float32(y))
	b.path.LineTo(float32(x+w), float32(y+h))
	b.path.LineTo(float32(x), float32(y+h))
	b.path.Close()
	b.add(c, 0)
}

func (b *shapeBatch) rectStroke(x, y, w, h, sw float64, c color.Color) {
	b.path.MoveTo(float32(x), float32(y))
	b.path.LineTo(float32(x+w), float32(y))
	b.path.LineTo(float32(x+w), float32(y+h))
	b.path.LineTo(float32(x), float32(y+h))
	b.path.Close()
	b.add(c, sw)
}

// The methods below mirror the vector package's helpers so drawing code can
// switch to the batch without other changes. The antialias flag is ignored:
// every batched shape is anti-aliased.

func (g *Game) vStrokeLine(dst *ebiten.Image, x0, y0, x1, y1, w float32, c color.Color, _ bool) {
	g.bat.target(dst)
	g.bat.line(float64(x0), float64(y0), float64(x1), float64(y1), float64(w), c)
}

func (g *Game) vDrawFilledCircle(dst *ebiten.Image, cx, cy, r float32, c color.Color, _ bool) {
	g.bat.target(dst)
	g.bat.circle(float64(cx), float64(cy), float64(r), c)
}

func (g *Game) vStrokeCircle(dst *ebiten.Image, cx, cy, r, w float32, c color.Color, _ bool) {
	g.bat.target(dst)
	g.bat.ring(float64(cx), float64(cy), float64(r), float64(w), c)
}

func (g *Game) vDrawFilledRect(dst *ebiten.Image, x, y, w, h float32, c color.Color, _ bool) {
	g.bat.target(dst)
	g.bat.rect(float64(x), float64(y), float64(w), float64(h), c)
}

func (g *Game) vStrokeRect(dst *ebiten.Image, x, y, w, h, sw float32, c color.Color, _ bool) {
	g.bat.target(dst)
	g.bat.rectStroke(float64(x), float64(y), float64(w), float64(h), float64(sw), c)
}
