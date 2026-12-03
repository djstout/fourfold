package main

import (
	"image"
	"image/png"
	"log"
	"os"

	"github.com/hajimehoshi/ebiten/v2"
)

// maybeScreenshot supports the -shot flag: after about two seconds it saves the
// whole window (panel included) to a PNG and the app quits.
func (g *Game) maybeScreenshot(screen *ebiten.Image) {
	if g.shotPath == "" || g.shotSaved || g.frame < 120 {
		return
	}
	img := image.NewRGBA(screen.Bounds())
	screen.ReadPixels(img.Pix)
	f, err := os.Create(g.shotPath)
	if err != nil {
		log.Printf("screenshot: %v", err)
		g.shotSaved = true
		return
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		log.Printf("screenshot: %v", err)
	}
	log.Printf("saved %s (%.0f fps)", g.shotPath, ebiten.ActualFPS())
	g.shotSaved = true
}
