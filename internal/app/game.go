package app

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"log"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"fourfold/internal/dataset"
	"fourfold/internal/geom"
	"fourfold/internal/spacetime"
)

// SceneKind is what the app is showing.
type SceneKind int

const (
	ScenePolytope  SceneKind = iota // regular 4D polytopes
	SceneFractal                    // quaternion Julia set
	SceneData                       // 4D scatter plot of a CSV dataset
	SceneSpacetime                  // worldlines, with w as time
)

// Mode selects how the 4D content is shown in our 3D space.
type Mode int

const (
	ModeShadow Mode = iota // projection from 4D into 3D
	ModeSlice              // cross-section where the content meets the hyperplane w = c
)

var defaultSpeed = [6]float64{0, 0, 0, 0.35, 0, 0.2} // XY XZ YZ XW YW ZW

// tourSpeeds turn every plane at unrelated rates, so the view never repeats:
// a "grand tour" through the 4D data.
var tourSpeeds = [6]float64{0.07, -0.05, 0.09, 0.13, -0.11, 0.08}

const (
	dt         = 1.0 / 60
	panelWidth = 320.0 // logical pixels
)

// Game holds all app state. It implements ebiten.Game.
type Game struct {
	scene   SceneKind
	shape   *geom.Polytope
	mode    Mode
	drag4D  bool
	playing bool
	speed   [6]float64
	angle   [6]float64

	yaw, pitch, zoom float64
	d4               float64 // viewer's distance along w for the polytope shadow
	slice            float64
	sweep            bool
	sweepT           float64

	// fractal
	juliaIdx int
	juliaC   geom.Vec4
	morph    bool
	morphT   float64
	fr       fractalRenderer

	// data explorer
	data     *dataset.Dataset
	dataCols [4]int // column for x, y, z, w (-1 = unused)
	colorCol int    // column that colours points (-1 = none)
	slab     float64
	touring  bool
	dataPts  []dataPt // last frame's points on screen, for hover
	hover    int      // row under the cursor, or -1
	pinned   int      // row whose details stay shown, or -1

	// spacetime
	scenarioIdx int

	// export
	rec       *Recorder
	finishing []*Recorder
	msgs      chan string
	toast     string
	toastLeft int
	saveShot  bool
	shotPath  string // -shot flag: save the whole window here, then quit
	shotSaved bool
	frame     int
	autoRec   string  // -record flag: "gif" or "frames"
	autoSecs  float64 // -seconds flag
	autoState int     // 0 waiting, 1 recording, 2 saving

	// ease of use
	showWelcome   bool
	showExplainer bool
	showAdvanced  bool
	speedMul      float64 // overall spin speed multiplier
	activeSlider  *widget // slider being dragged
	gaugeDrag     bool    // dragging the slice marker on the w gauge
	hasDragged    bool    // hide the mouse hint after the first drag
	stageUI       []widget
	toolbar       []widget
	bgImg         *ebiten.Image
	tipText       string
	tipKey        string
	tipSince      int
	prefs         Prefs
	prefsPath     string

	// window, panel and input
	w, h          int
	scale         float64
	fonts         *fontSet
	ui            []widget
	showPanel     bool
	showHelp      bool
	panelScroll   float64
	panelContentH float64
	stageImg      *ebiten.Image
	panelImg      *ebiten.Image
	bat           shapeBatch
	texts         []queuedText
	panelSig      uint64
	dragButton    ebiten.MouseButton
	dragging      bool
	dragMoved     float64
	lastX, lastY  int
}

// logFPS prints the frame rate once a second when FOURFOLD_FPS is set.
var logFPS = os.Getenv("FOURFOLD_FPS") != ""

// NewGame returns the app showing a tesseract turning in XW and ZW.
func NewGame() *Game {
	g := &Game{
		shape:     geom.NewPolytope(geom.Tesseract),
		playing:   true,
		showPanel: true,
		scale:     1,
		hover:     -1,
		pinned:    -1,
		colorCol:  -1,
		slab:      0.3,
		msgs:      make(chan string, 16),
		juliaC:    JuliaPresets[0].C,

		showExplainer: true,
		speedMul:      1,
	}
	g.reset()
	return g
}

// notify shows a short message at the bottom of the stage.
func (g *Game) notify(msg string) {
	log.Print(msg)
	g.toast, g.toastLeft = msg, 60*5
}

func (g *Game) scenario() *spacetime.Scenario { return spacetime.Scenarios[g.scenarioIdx] }

// reset restores the starting rotation and camera for the current scene.
func (g *Game) reset() {
	g.yaw, g.pitch, g.zoom = 0.55, -0.35, 1
	g.d4 = 3.2
	g.touring = false
	g.speedMul = 1
	switch g.scene {
	case SceneData:
		g.angle, g.speed = [6]float64{}, [6]float64{}
	case SceneSpacetime:
		g.angle, g.speed = g.scenario().Angles, [6]float64{}
		g.yaw, g.pitch = 0.45, -0.3
		if g.scenario().Angles == spacetime.TimeRight { // read it like a graph
			g.yaw, g.pitch = 0.15, -0.1
		}
	default:
		g.angle, g.speed = [6]float64{}, defaultSpeed
	}
}

// setScene switches what the app shows and sets sensible starting values.
func (g *Game) setScene(s SceneKind) {
	if s == SceneData && g.data == nil {
		d, err := dataset.LoadSample(dataset.Samples[0].Key)
		if err != nil {
			g.notify("Could not load sample data: " + err.Error())
			return
		}
		g.setDataset(d)
	}
	g.scene = s
	g.mode, g.sweep, g.slice, g.morph = ModeShadow, false, 0, false
	g.hover, g.pinned = -1, -1
	g.playing = true
	if s == SceneSpacetime {
		g.slice, g.sweep = -geom.Circumradius, true // play the scenario from the start
	}
	g.reset()
}

func (g *Game) setShape(k geom.ShapeKind) {
	g.shape = geom.NewPolytope(k)
	if g.scene != ScenePolytope {
		g.setScene(ScenePolytope)
	}
}

func (g *Game) setDataset(d *dataset.Dataset) {
	g.data = d
	g.dataCols = d.DefaultAxes()
	g.colorCol = d.DefaultColour()
	g.hover, g.pinned = -1, -1
}

func (g *Game) loadSampleData(key string) {
	d, err := dataset.LoadSample(key)
	if err != nil {
		g.notify(err.Error())
		return
	}
	g.setDataset(d)
	g.setScene(SceneData)
}

// cycleAxis moves one axis to the next numeric column.
func (g *Game) cycleAxis(axis int) {
	cols := g.data.NumericCols()
	cur := -1
	for i, c := range cols {
		if c == g.dataCols[axis] {
			cur = i
		}
	}
	g.dataCols[axis] = cols[(cur+1)%len(cols)]
}

// cycleColour moves through each categorical column, each numeric column, then none.
func (g *Game) cycleColour() {
	opts := append(g.data.ColourCols(), -1)
	for i, c := range opts {
		if c == g.colorCol {
			g.colorCol = opts[(i+1)%len(opts)]
			return
		}
	}
	g.colorCol = opts[0]
}

func (g *Game) toggleTour() {
	g.touring = !g.touring
	if g.touring {
		g.speed, g.playing = tourSpeeds, true
	} else {
		g.speed = [6]float64{}
	}
}

func (g *Game) stepScenario(d int) {
	n := len(spacetime.Scenarios)
	g.scenarioIdx = ((g.scenarioIdx+d)%n + n) % n
	g.setScene(SceneSpacetime)
}

func (g *Game) toggleMode() {
	if g.mode == ModeShadow {
		g.mode = ModeSlice
	} else {
		g.mode = ModeShadow
	}
}

func (g *Game) toggleSweep() {
	g.sweep = !g.sweep
	g.sweepT = math.Asin(clamp(g.slice/geom.Circumradius, -1, 1))
}

func (g *Game) nudgeSlice(d float64) {
	g.sweep = false
	g.slice = clamp(g.slice+d, -geom.Circumradius, geom.Circumradius)
}

func (g *Game) nudgeSpeed(i int, d float64) {
	g.touring = false
	g.speed[i] = clamp(math.Round((g.speed[i]+d)*100)/100, -1, 1)
}

func (g *Game) saveScene() {
	path, err := g.SaveScene()
	if err != nil {
		g.notify("Could not save scene: " + err.Error())
		return
	}
	g.notify("Saved " + path + ". Drop it on the window to return to this view.")
}

func (g *Game) toggleRecording(kind RecKind) {
	if g.rec != nil {
		was := g.rec.Kind
		g.rec.Stop()
		g.finishing = append(g.finishing, g.rec)
		g.rec = nil
		g.notify("Saving recording…")
		if was == kind {
			return
		}
	}
	_, _, fw, fh := g.stageRect()
	r, err := NewRecorder(kind, int(fw), int(fh), g.frame)
	if err != nil {
		g.notify("Could not start recording: " + err.Error())
		return
	}
	g.rec = r
}

func (g *Game) panelW() float64 {
	if !g.showPanel {
		return 0
	}
	return panelWidth * g.scale
}

// Update handles input and advances the animation. Ebitengine calls it 60 times per second.
func (g *Game) Update() error {
	g.frame++
	if logFPS && g.frame%60 == 0 {
		log.Printf("fps %.0f  tps %.0f", ebiten.ActualFPS(), ebiten.ActualTPS())
	}
	if g.shotSaved && g.shotPath != "" {
		return ebiten.Termination
	}
	g.pollMessages()
	if done := g.updateAutoRecord(); done {
		return ebiten.Termination
	}
	g.handleDrops()
	g.ui = g.buildUI()
	g.stageUI = g.buildStageUI()
	g.toolbar = g.buildToolbar()
	g.trackTooltip()
	g.handleKeys()
	g.handleMouse()

	if g.playing {
		for i := range g.angle {
			g.angle[i] += g.speed[i] * g.speedMul * dt
		}
	}
	if g.scene == SceneFractal {
		g.updateJulia()
	}
	if g.sweep {
		if g.scene == SceneSpacetime { // play time forward and loop
			g.slice += dt * 2 * geom.Circumradius / 10
			if g.slice > geom.Circumradius {
				g.slice = -geom.Circumradius
			}
		} else {
			g.sweepT += dt * 0.55
			g.slice = geom.Circumradius * math.Sin(g.sweepT)
		}
	}
	if g.toastLeft > 0 {
		g.toastLeft--
	}
	if g.rec != nil && g.rec.stopped { // reached its length limit
		g.finishing = append(g.finishing, g.rec)
		g.rec = nil
	}
	return nil
}

// updateAutoRecord drives the -record flag: record for -seconds, wait for the
// files to be written, then quit. It reports true when the app should exit.
func (g *Game) updateAutoRecord() bool {
	if g.autoRec == "" {
		return false
	}
	switch g.autoState {
	case 0:
		if g.frame >= 30 { // let the window settle first
			kind := RecGIF
			if g.autoRec == "frames" {
				kind = RecPNG
			}
			g.toggleRecording(kind)
			if g.rec == nil {
				return true
			}
			g.autoState = 1
		}
	case 1:
		if g.rec == nil || g.rec.Seconds(g.frame) >= g.autoSecs {
			if g.rec != nil {
				g.rec.Stop()
				g.finishing = append(g.finishing, g.rec)
				g.rec = nil
			}
			g.autoState = 2
		}
	case 2:
		return len(g.finishing) == 0
	}
	return false
}

func (g *Game) pollMessages() {
	for done := false; !done; {
		select {
		case m := <-g.msgs:
			g.notify(m)
		default:
			done = true
		}
	}
	keep := g.finishing[:0]
	for _, r := range g.finishing {
		select {
		case m := <-r.Done():
			g.notify(m)
		default:
			keep = append(keep, r)
		}
	}
	g.finishing = keep
}

// handleDrops opens CSV files and saved scenes dragged onto the window.
func (g *Game) handleDrops() {
	dropped := ebiten.DroppedFiles()
	if dropped == nil {
		return
	}
	entries, err := fs.ReadDir(dropped, ".")
	if err != nil {
		g.notify("Could not read the dropped files: " + err.Error())
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		b, err := fs.ReadFile(dropped, e.Name())
		if err != nil {
			g.notify("Could not read " + e.Name() + ": " + err.Error())
			continue
		}
		g.openFile(e.Name(), "dropped:"+e.Name(), b)
	}
}

// openFile loads a dataset or scene, chosen by file extension.
func (g *Game) openFile(name, source string, b []byte) {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".json":
		if err := g.LoadScene(b); err != nil {
			g.notify(err.Error())
			return
		}
		g.notify("Opened scene " + filepath.Base(name))
	case ".csv", ".tsv", ".txt":
		d, err := dataset.ParseCSV(name, b)
		if err != nil {
			g.notify(err.Error())
			return
		}
		d.Source = source
		g.setDataset(d)
		g.setScene(SceneData)
		g.notify("Loaded " + filepath.Base(name) + ": " + plural(len(d.Raw), "row") + ", " + plural(len(d.NumericCols()), "numeric column"))
	default:
		g.notify("Can't open " + name + ". Drop a .csv file or a saved scene (.json).")
	}
}

func (g *Game) handleKeys() {
	cmd := ebiten.IsKeyPressed(ebiten.KeyMeta) || ebiten.IsKeyPressed(ebiten.KeyControl)
	shift := ebiten.IsKeyPressed(ebiten.KeyShift)
	if g.showWelcome {
		if inpututil.IsKeyJustPressed(ebiten.KeyEscape) || inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeySpace) {
			g.showWelcome = false
		}
		return
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyI) {
		g.setExplainer(!g.showExplainer)
	}
	if cmd {
		if inpututil.IsKeyJustPressed(ebiten.KeyS) {
			g.saveScene()
		}
		return // leave other shortcuts to the system while ⌘/Ctrl is held
	}
	for i, k := range []ebiten.Key{ebiten.Key1, ebiten.Key2, ebiten.Key3, ebiten.Key4} {
		if inpututil.IsKeyJustPressed(k) {
			g.setShape(geom.ShapeOrder[i])
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.Key5) {
		g.setScene(SceneFractal)
	}
	if inpututil.IsKeyJustPressed(ebiten.Key6) {
		g.setScene(SceneData)
	}
	if inpututil.IsKeyJustPressed(ebiten.Key7) {
		g.setScene(SceneSpacetime)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyComma) || inpututil.IsKeyJustPressed(ebiten.KeyPeriod) {
		d := 1
		if inpututil.IsKeyJustPressed(ebiten.KeyComma) {
			d = -1
		}
		switch g.scene {
		case SceneFractal:
			g.stepPreset(d)
		case SceneSpacetime:
			g.stepScenario(d)
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyM) && g.scene == SceneFractal {
		g.toggleMorph()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyT) && g.scene == SceneData {
		g.toggleTour()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyV) || inpututil.IsKeyJustPressed(ebiten.KeyTab) {
		if g.scene != SceneFractal {
			g.toggleMode()
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		g.playing = !g.playing
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyR) {
		g.reset()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyH) {
		g.showPanel = !g.showPanel
	}
	if inpututil.IsKeyJustPressed(ebiten.KeySlash) || inpututil.IsKeyJustPressed(ebiten.KeyF1) {
		g.showHelp = !g.showHelp
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		g.showHelp, g.pinned = false, -1
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyP) {
		g.saveShot = true
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyG) {
		if shift {
			g.toggleRecording(RecPNG)
		} else {
			g.toggleRecording(RecGIF)
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF) {
		ebiten.SetFullscreen(!ebiten.IsFullscreen())
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) {
		g.toggleSweep()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyK) {
		g.drag4D = !g.drag4D
	}
	if ebiten.IsKeyPressed(ebiten.KeyArrowUp) {
		g.nudgeSlice(0.9 * dt)
	}
	if ebiten.IsKeyPressed(ebiten.KeyArrowDown) {
		g.nudgeSlice(-0.9 * dt)
	}
	if ebiten.IsKeyPressed(ebiten.KeyBracketRight) {
		if g.scene == SceneData {
			g.slab = clamp(g.slab+0.4*dt, 0.05, 1.5)
		} else {
			g.d4 = clamp(g.d4+3*dt, 2.3, 12)
		}
	}
	if ebiten.IsKeyPressed(ebiten.KeyBracketLeft) {
		if g.scene == SceneData {
			g.slab = clamp(g.slab-0.4*dt, 0.05, 1.5)
		} else {
			g.d4 = clamp(g.d4-3*dt, 2.3, 12)
		}
	}
	// Q/A XW, W/S YW, E/D ZW: the planes that reach into the fourth dimension.
	speedKeys := []struct {
		up, down ebiten.Key
		plane    int
	}{{ebiten.KeyQ, ebiten.KeyA, 3}, {ebiten.KeyW, ebiten.KeyS, 4}, {ebiten.KeyE, ebiten.KeyD, 5}}
	for _, sk := range speedKeys {
		if inpututil.IsKeyJustPressed(sk.up) {
			g.nudgeSpeed(sk.plane, 0.05)
		}
		if inpututil.IsKeyJustPressed(sk.down) {
			g.nudgeSpeed(sk.plane, -0.05)
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.Key0) {
		g.speed, g.touring = [6]float64{}, false
	}
}

// sliceApplies reports whether the current view has a slice (or time) to move.
func (g *Game) sliceApplies() bool {
	return g.scene == SceneFractal || g.scene == SceneSpacetime || g.mode == ModeSlice
}

// trackTooltip notes which control is under the cursor so its tip can appear after a pause.
func (g *Game) trackTooltip() {
	mx, my := ebiten.CursorPosition()
	fx, fy := float64(mx), float64(my)
	tip, key := "", ""
	lists := [][]widget{g.stageUI, g.toolbar}
	if fy >= g.toolbarH() { // panel controls scrolled under the toolbar are hidden
		lists = append(lists, g.ui)
	}
	if g.showWelcome || g.showHelp {
		lists = [][]widget{g.stageUI}
	}
	for _, list := range lists {
		for _, w := range list {
			if w.tip != "" && w.contains(fx, fy) {
				tip, key = w.tip, fmt.Sprintf("%s@%.0f,%.0f", w.text, w.x, w.y+g.panelScroll)
			}
		}
	}
	if key != g.tipKey {
		g.tipKey, g.tipSince = key, g.frame
	}
	g.tipText = tip
}

func (g *Game) handleMouse() {
	mx, my := ebiten.CursorPosition()
	fx, fy := float64(mx), float64(my)
	_, oy, sw, sh := g.stageRect()
	overStage := fx < sw && fy >= oy && fy < oy+sh
	ly := fy - oy // cursor y in stage coordinates
	pressed := inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft)

	// A dialog takes every click while it is open.
	if g.showWelcome || g.showHelp {
		if pressed {
			for _, w := range g.stageUI {
				if w.onClick != nil && w.contains(fx, fy) {
					w.onClick()
					break
				}
			}
		}
		return
	}

	if pressed {
		handled := false
		inPanel := fx >= sw && fy >= g.toolbarH()
		// Sliders start a drag.
		for _, w := range g.ui {
			if inPanel && w.kind == wSlider && w.contains(fx, fy) {
				ww := w
				g.activeSlider, handled = &ww, true
				break
			}
		}
		// The toolbar, then things over the stage, then the panel.
		for li, list := range [][]widget{g.toolbar, g.stageUI, g.ui} {
			for _, w := range list {
				if handled {
					break
				}
				if li == 2 && !inPanel {
					continue
				}
				if w.kind != wSlider && w.onClick != nil && w.contains(fx, fy) {
					w.onClick()
					handled = true
				}
			}
		}
		// Clicks inside the explanation card do nothing else.
		for _, w := range g.stageUI {
			if !handled && w.kind == wBox && w.contains(fx, fy) {
				handled = true
			}
		}
		// The w gauge: click or drag to place the slice. In a shadow view this switches to slicing.
		if !handled && overStage {
			x, y0, y1 := g.gaugeGeom(sw, sh)
			if math.Abs(fx-x) < 28*g.scale && ly > y0-12*g.scale && ly < y1+12*g.scale {
				if !g.sliceApplies() {
					g.mode = ModeSlice
				}
				g.gaugeDrag, handled = true, true
			}
		}
		if !handled && overStage {
			g.dragging, g.dragButton, g.lastX, g.lastY, g.dragMoved = true, ebiten.MouseButtonLeft, mx, my, 0
		}
	}
	if g.activeSlider != nil {
		if !ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
			g.activeSlider = nil
		} else {
			sl := g.activeSlider
			r := 7 * g.scale
			sl.onChange(clamp((fx-sl.x-r)/(sl.w-2*r), 0, 1))
		}
	}
	if g.gaugeDrag {
		if !ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
			g.gaugeDrag = false
		} else {
			_, y0, y1 := g.gaugeGeom(sw, sh)
			g.sweep = false
			g.slice = clamp(-geom.Circumradius+(y1-ly)/(y1-y0)*2*geom.Circumradius, -geom.Circumradius, geom.Circumradius)
		}
	}

	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) && overStage {
		g.dragging, g.dragButton, g.lastX, g.lastY, g.dragMoved = true, ebiten.MouseButtonRight, mx, my, 0
	}
	if g.dragging {
		if !ebiten.IsMouseButtonPressed(g.dragButton) {
			g.dragging = false
			// A click without dragging pins (or unpins) the data point under the cursor.
			if g.scene == SceneData && g.dragButton == ebiten.MouseButtonLeft && g.dragMoved < 4*g.scale {
				if g.hover >= 0 && g.hover != g.pinned {
					g.pinned = g.hover
				} else {
					g.pinned = -1
				}
			}
		} else {
			dx := float64(mx-g.lastX) / g.scale
			dy := float64(my-g.lastY) / g.scale
			g.dragMoved += math.Abs(float64(mx-g.lastX)) + math.Abs(float64(my-g.lastY))
			if g.dragMoved > 20*g.scale {
				g.hasDragged = true
			}
			g.lastX, g.lastY = mx, my
			fourD := g.drag4D || g.dragButton == ebiten.MouseButtonRight || ebiten.IsKeyPressed(ebiten.KeyShift)
			if fourD {
				g.angle[3] += dx * 0.01 // XW
				g.angle[4] -= dy * 0.01 // YW
			} else {
				g.yaw += dx * 0.01
				g.pitch = clamp(g.pitch+dy*0.01, -1.5, 1.5)
			}
		}
	}
	if _, wy := ebiten.Wheel(); wy != 0 {
		if overStage {
			g.zoom = clamp(g.zoom*math.Pow(1.1, wy), 0.4, 4)
		} else if fx >= sw {
			maxScroll := math.Max(0, g.panelContentH-(float64(g.h)-g.toolbarH()))
			g.panelScroll = clamp(g.panelScroll-wy*40*g.scale, 0, maxScroll)
		}
	}

	// Data hover: the nearest visible point within a few pixels of the cursor.
	g.hover = -1
	if g.scene == SceneData && overStage && !g.dragging {
		best := math.Pow(9*g.scale, 2)
		for _, p := range g.dataPts {
			if !p.in {
				continue
			}
			if d := (p.x-fx)*(p.x-fx) + (p.y-ly)*(p.y-ly); d < best {
				best, g.hover = d, p.row
			}
		}
	}
}

// saveStageShot writes the stage (without the panel) to exports/ in the background.
func (g *Game) saveStageShot(stage *ebiten.Image) {
	img := image.NewRGBA(stage.Bounds())
	stage.ReadPixels(img.Pix)
	path := filepath.Join(exportDir(), "fourfold-"+time.Now().Format("20060102-150405")+".png")
	go func() {
		var buf bytes.Buffer
		err := png.Encode(&buf, img)
		if err == nil {
			err = os.MkdirAll(exportDir(), 0o755)
		}
		if err == nil {
			err = os.WriteFile(path, buf.Bytes(), 0o644)
		}
		if err != nil {
			g.msgs <- "Could not save screenshot: " + err.Error()
			return
		}
		g.msgs <- "Saved screenshot " + path
	}()
}

// Layout renders at the display's native pixel density so lines stay crisp on Retina screens.
func (g *Game) Layout(outsideW, outsideH int) (int, int) {
	s := ebiten.Monitor().DeviceScaleFactor()
	if s != g.scale || g.fonts == nil {
		g.scale = s
		g.fonts = newFontSet(s)
	}
	g.w, g.h = int(float64(outsideW)*s), int(float64(outsideH)*s)
	return g.w, g.h
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return strconv.Itoa(n) + " " + word + "s"
}
