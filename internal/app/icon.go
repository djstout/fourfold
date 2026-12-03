package app

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"

	xvector "golang.org/x/image/vector"

	"fourfold/internal/geom"
)

// renderIcon draws the app icon: the shadow of a tesseract on a rounded dark tile.
func renderIcon(size int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	S := float64(size)

	// Tile with a vertical gradient, inset like a macOS app icon.
	grad := image.NewRGBA(img.Bounds())
	top, bot := color.NRGBA{0x1f, 0x25, 0x3d, 0xff}, color.NRGBA{0x0a, 0x0c, 0x15, 0xff}
	for y := 0; y < size; y++ {
		t := float64(y) / S
		c := color.NRGBA{lerp8(top.R, bot.R, t), lerp8(top.G, bot.G, t), lerp8(top.B, bot.B, t), 0xff}
		for x := 0; x < size; x++ {
			grad.Set(x, y, c)
		}
	}
	z := xvector.NewRasterizer(size, size)
	in, r := 0.1*S, 0.2*S
	rasterRoundRect(z, in, in, S-2*in, S-2*in, r)
	z.Draw(img, img.Bounds(), grad, image.Point{})

	// The tesseract, turned a little through 4D and seen from above and to the side.
	p := geom.NewPolytope(geom.Tesseract)
	angles := [6]float64{0, 0, 0, 0.45, 0, 0.3}
	yaw, pitch := 0.6, -0.42
	type pt struct{ x, y, z, w float64 }
	pts := make([]pt, len(p.Verts))
	for i, v := range p.Verts {
		q := geom.Rotate(v, angles)
		k := 3.2 / (3.2 - q[3])
		x, y, zz := q[0]*k, q[1]*k, q[2]*k
		x1 := x*math.Cos(yaw) + zz*math.Sin(yaw)
		z1 := -x*math.Sin(yaw) + zz*math.Cos(yaw)
		y2 := y*math.Cos(pitch) - z1*math.Sin(pitch)
		z2 := y*math.Sin(pitch) + z1*math.Cos(pitch)
		sc := S * 0.14
		pts[i] = pt{S/2 + x1*sc, S/2 - y2*sc, z2, q[3]}
	}
	edges := append([][2]int(nil), p.Edges...)
	sort.Slice(edges, func(i, j int) bool {
		return pts[edges[i][0]].z+pts[edges[i][1]].z < pts[edges[j][0]].z+pts[edges[j][1]].z
	})
	lw := math.Max(1.2, S*0.022)
	for _, e := range edges {
		a, b := pts[e[0]], pts[e[1]]
		depth := clamp(((a.z+b.z)/2+3)/6, 0, 1)
		c := wColor((a.w+b.w)/2, 0.55+0.45*depth)
		strokeSegment(img, a.x, a.y, b.x, b.y, lw*(0.75+0.5*depth), c)
	}
	for _, q := range pts {
		fillDot(img, q.x, q.y, lw*1.1, wColor(q.w, 1))
	}
	return img
}

func lerp8(a, b uint8, t float64) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*t + 0.5) }

func rasterRoundRect(z *xvector.Rasterizer, x, y, w, h, r float64) {
	const k = 0.5523 // Bézier approximation of a quarter circle
	X, Y, W, H, R := float32(x), float32(y), float32(w), float32(h), float32(r)
	K := float32(k) * R
	z.MoveTo(X+R, Y)
	z.LineTo(X+W-R, Y)
	z.CubeTo(X+W-R+K, Y, X+W, Y+R-K, X+W, Y+R)
	z.LineTo(X+W, Y+H-R)
	z.CubeTo(X+W, Y+H-R+K, X+W-R+K, Y+H, X+W-R, Y+H)
	z.LineTo(X+R, Y+H)
	z.CubeTo(X+R-K, Y+H, X, Y+H-R+K, X, Y+H-R)
	z.LineTo(X, Y+R)
	z.CubeTo(X, Y+R-K, X+R-K, Y, X+R, Y)
	z.ClosePath()
}

func strokeSegment(dst *image.RGBA, x0, y0, x1, y1, w float64, c color.Color) {
	dx, dy := x1-x0, y1-y0
	l := math.Hypot(dx, dy)
	if l == 0 {
		return
	}
	nx, ny := -dy/l*w/2, dx/l*w/2
	b := dst.Bounds()
	z := xvector.NewRasterizer(b.Dx(), b.Dy())
	z.MoveTo(float32(x0+nx), float32(y0+ny))
	z.LineTo(float32(x1+nx), float32(y1+ny))
	z.LineTo(float32(x1-nx), float32(y1-ny))
	z.LineTo(float32(x0-nx), float32(y0-ny))
	z.ClosePath()
	z.Draw(dst, b, image.NewUniform(c), image.Point{})
}

func fillDot(dst *image.RGBA, cx, cy, r float64, c color.Color) {
	b := dst.Bounds()
	z := xvector.NewRasterizer(b.Dx(), b.Dy())
	const n = 24
	for i := 0; i <= n; i++ {
		a := 2 * math.Pi * float64(i) / n
		x, y := float32(cx+r*math.Cos(a)), float32(cy+r*math.Sin(a))
		if i == 0 {
			z.MoveTo(x, y)
		} else {
			z.LineTo(x, y)
		}
	}
	z.ClosePath()
	z.Draw(dst, b, image.NewUniform(c), image.Point{})
}

// windowIcons are the sizes handed to the window system (ignored on macOS,
// where the app bundle's icon is used).
func windowIcons() []image.Image {
	var out []image.Image
	for _, s := range []int{16, 32, 48, 128, 256} {
		out = append(out, renderIcon(s))
	}
	return out
}

// writeIconset writes the PNGs that macOS's iconutil turns into an .icns file.
func writeIconset(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, s := range []int{16, 32, 128, 256, 512} {
		for _, scale := range []int{1, 2} {
			name := fmt.Sprintf("icon_%dx%d.png", s, s)
			if scale == 2 {
				name = fmt.Sprintf("icon_%dx%d@2x.png", s, s)
			}
			f, err := os.Create(filepath.Join(dir, name))
			if err != nil {
				return err
			}
			img := image.Image(renderIcon(s * scale))
			if err := png.Encode(f, img); err != nil {
				f.Close()
				return err
			}
			f.Close()
		}
	}
	return nil
}
