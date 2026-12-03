package app

import (
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"fourfold/internal/geom"
)

// RecKind is the output format of a recording.
type RecKind int

const (
	RecGIF RecKind = iota // animated GIF, 20 fps, up to 15 s, 720 px wide
	RecPNG                // numbered PNG frames, 30 fps, up to 1920 px wide, for video editors
)

type recJob struct {
	img *image.RGBA
	n   int
}

// Recorder captures the stage while the app runs. Frames are encoded on
// background goroutines so the animation keeps running smoothly.
type Recorder struct {
	Kind       RecKind
	Path       string
	every      int // capture every Nth tick (60 ticks per second)
	maxFrames  int
	w, h       int
	small      *ebiten.Image
	jobs       chan recJob
	captured   int
	dropped    int
	startFrame int
	stopped    bool
	done       chan string
}

// NewRecorder starts a recording of a stage of the given pixel size.
func NewRecorder(kind RecKind, stageW, stageH, frame int) (*Recorder, error) {
	stamp := time.Now().Format("20060102-150405")
	r := &Recorder{Kind: kind, startFrame: frame, jobs: make(chan recJob, 48), done: make(chan string, 1)}
	maxW := 720
	r.every, r.maxFrames = 3, 15*20
	if kind == RecPNG {
		maxW, r.every, r.maxFrames = 1920, 2, 120*30
	}
	r.w = min(stageW, maxW) &^ 1
	r.h = (stageH * r.w / stageW) &^ 1
	if r.w < 2 || r.h < 2 {
		return nil, fmt.Errorf("the window is too small to record")
	}
	if err := os.MkdirAll(exportDir(), 0o755); err != nil {
		return nil, err
	}
	r.small = ebiten.NewImage(r.w, r.h)
	if kind == RecGIF {
		r.Path = filepath.Join(exportDir(), "fourfold-"+stamp+".gif")
		go r.gifWorker()
	} else {
		r.Path = filepath.Join(exportDir(), "frames-"+stamp)
		if err := os.MkdirAll(r.Path, 0o755); err != nil {
			return nil, err
		}
		go r.pngWorkers()
	}
	return r, nil
}

// Capture grabs the stage if this tick is due. Call it from Draw.
func (r *Recorder) Capture(stage *ebiten.Image, frame int) {
	if r.stopped || (frame-r.startFrame)%r.every != 0 {
		return
	}
	r.small.Clear()
	b := stage.Bounds()
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Scale(float64(r.w)/float64(b.Dx()), float64(r.h)/float64(b.Dy()))
	r.small.DrawImage(stage, op)
	img := image.NewRGBA(image.Rect(0, 0, r.w, r.h))
	r.small.ReadPixels(img.Pix)
	select {
	case r.jobs <- recJob{img, r.captured}:
		r.captured++
	default:
		r.dropped++ // encoder is behind; skip rather than stall the app
	}
	if r.captured >= r.maxFrames {
		r.Stop()
	}
}

// Stop ends capture. Encoding finishes in the background; Done reports the result.
func (r *Recorder) Stop() {
	if !r.stopped {
		r.stopped = true
		close(r.jobs)
	}
}

// Done delivers one message when all files are written.
func (r *Recorder) Done() <-chan string { return r.done }

// Seconds is how long the recording has been running.
func (r *Recorder) Seconds(frame int) float64 { return float64(frame-r.startFrame) / 60 }

func (r *Recorder) gifWorker() {
	pal := gifPalette()
	lut := buildLUT(pal)
	out := &gif.GIF{}
	delay := r.every * 100 / 60 // in hundredths of a second
	for j := range r.jobs {
		p := image.NewPaletted(j.img.Bounds(), pal)
		for i := 0; i < len(j.img.Pix); i += 4 {
			px := j.img.Pix[i : i+3 : i+3]
			p.Pix[i/4] = lut[int(px[0]>>3)<<10|int(px[1]>>3)<<5|int(px[2]>>3)]
		}
		out.Image = append(out.Image, p)
		out.Delay = append(out.Delay, delay)
	}
	if len(out.Image) == 0 {
		r.done <- "Recording stopped before any frames were captured"
		return
	}
	f, err := os.Create(r.Path)
	if err != nil {
		r.done <- "Could not save GIF: " + err.Error()
		return
	}
	defer f.Close()
	if err := gif.EncodeAll(f, out); err != nil {
		r.done <- "Could not save GIF: " + err.Error()
		return
	}
	r.done <- fmt.Sprintf("Saved %s (%d frames, %.1f s)%s", r.Path, len(out.Image), float64(len(out.Image)*delay)/100, r.droppedNote())
}

func (r *Recorder) pngWorkers() {
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range r.jobs {
				f, err := os.Create(filepath.Join(r.Path, fmt.Sprintf("frame-%05d.png", j.n+1)))
				if err == nil {
					err = enc.Encode(f, j.img)
					f.Close()
				}
				if err != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					mu.Unlock()
				}
			}
		}()
	}
	wg.Wait()
	if firstErr != nil {
		r.done <- "Some frames could not be saved: " + firstErr.Error()
		return
	}
	r.done <- fmt.Sprintf("Saved %d frames to %s/ at 30 fps%s", r.captured, r.Path, r.droppedNote())
}

func (r *Recorder) droppedNote() string {
	if r.dropped == 0 {
		return ""
	}
	return fmt.Sprintf(" — %d frames skipped because encoding fell behind", r.dropped)
}

// gifPalette is built from the app's own colours at many brightness levels,
// which keeps gradients smooth without dithering noise.
func gifPalette() color.Palette {
	mixc := func(a, b color.NRGBA, t float64) color.RGBA {
		l := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t + 0.5) }
		return color.RGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), 0xff}
	}
	white := color.NRGBA{0xff, 0xff, 0xff, 0xff}
	pal := color.Palette{color.RGBA{colBG.R, colBG.G, colBG.B, 0xff}, mixc(colPanel, colPanel, 0), mixc(colLine, colLine, 0)}
	var bases []color.NRGBA
	for i := range 12 {
		bases = append(bases, wColor(-geom.Circumradius+2*geom.Circumradius*float64(i)/11, 1))
	}
	bases = append(bases, catColors[2:]...) // the first two equal the ramp's ends
	bases = append(bases, colAccent, colInk, colMuted, colRec)
	for _, c := range bases {
		for _, k := range []float64{0.12, 0.25, 0.4, 0.55, 0.7, 0.85, 1} {
			pal = append(pal, mixc(colBG, c, k))
		}
	}
	for i := range 12 {
		c := wColor(-geom.Circumradius+2*geom.Circumradius*float64(i)/11, 1)
		pal = append(pal, mixc(c, white, 0.35), mixc(c, white, 0.7))
	}
	for i := 0; len(pal) < 256; i++ {
		v := uint8(i * 255 / 15)
		pal = append(pal, color.RGBA{v, v, v, 0xff})
		if i == 15 {
			break
		}
	}
	if len(pal) > 256 {
		pal = pal[:256]
	}
	return pal
}

// buildLUT maps every 15-bit colour to its nearest palette entry.
func buildLUT(pal color.Palette) []uint8 {
	lut := make([]uint8, 1<<15)
	for i := range lut {
		r := uint8(i>>10&31)<<3 | 4
		g := uint8(i>>5&31)<<3 | 4
		b := uint8(i&31)<<3 | 4
		lut[i] = uint8(pal.Index(color.RGBA{r, g, b, 0xff}))
	}
	return lut
}
