package app

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"fourfold/internal/geom"
)

// Prefs are remembered between runs.
type Prefs struct {
	HideWelcome   bool `json:"hideWelcome"`
	HideExplainer bool `json:"hideExplainer"`
}

func prefsFile() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "fourfold", "prefs.json")
}

// legacyPrefsFile is where preferences were kept before the app was renamed.
func legacyPrefsFile() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "tesseract-window", "prefs.json")
}

func loadPrefs(path string) Prefs {
	var p Prefs
	if path == "" {
		return p
	}
	b, err := os.ReadFile(path)
	if err != nil && path == prefsFile() {
		b, err = os.ReadFile(legacyPrefsFile()) // carry over choices made before the rename
	}
	if err == nil {
		_ = json.Unmarshal(b, &p)
	}
	return p
}

func (g *Game) savePrefs() {
	if g.prefsPath == "" {
		return
	}
	b, _ := json.MarshalIndent(g.prefs, "", "  ")
	if err := os.MkdirAll(filepath.Dir(g.prefsPath), 0o755); err == nil {
		_ = os.WriteFile(g.prefsPath, b, 0o644)
	}
}

func (g *Game) setExplainer(show bool) {
	g.showExplainer = show
	g.prefs.HideExplainer = !show
	g.savePrefs()
}

const welcomeIntro = "You live in three dimensions, so you can't see a 4D object directly. " +
	"What you can see is its shadow, or the slice where it passes through our space. " +
	"Everything in this app is shown one of those two ways. Pick something to explore:"

const mouseHint = "Drag to look around  ·  Shift-drag to turn through 4D  ·  Scroll to zoom"

var welcomeCards = []struct {
	scene       SceneKind
	title, desc string
}{
	{ScenePolytope, "4D shapes", "Start here. The tesseract (a 4D cube) and its relatives, as shadows and slices."},
	{SceneFractal, "4D fractal", "A fractal that only fully exists in four dimensions, seen one slice at a time."},
	{SceneData, "4D data", "A table with four measurements per row, plotted as one 4D picture. Works with your own CSV files."},
	{SceneSpacetime, "Spacetime", "Use time as the 4th dimension, so motion becomes a shape you can see all at once."},
}

// explainer describes, in plain language, what the current mode and view show.
func (g *Game) explainer() (title, body string) {
	switch g.scene {
	case ScenePolytope:
		if g.mode == ModeShadow {
			body = "A wire cube under a lamp casts a flat shadow. Here a 4D shape casts a 3D shadow onto your screen. " +
				"As it turns through the 4th dimension, parts seem to pass through each other, but the shape never bends: only its shadow changes."
			if g.shape.Kind == geom.Tesseract {
				body += " The inner and outer cubes are 2 of its 8 cubes; the other 6 look squashed because they tilt into the 4th dimension."
			}
			return "The shadow of a 4D shape", body
		}
		return "A slice through a 4D shape",
			"If a ball passed through a flat world, the people living there would see a dot grow into a circle and shrink away. " +
				"Here a 4D shape passes through our 3D space. The bright outline is where it crosses, and the faint lines are its shadow for reference. " +
				"Drag the marker on the gauge at the right, or press Sweep through, to move the slice."
	case SceneFractal:
		return "A slice of a 4D fractal",
			"Every point in this object is a 4D number called a quaternion. The solid is made of the points that stay small " +
				"when you square them and add a constant c, over and over. We can only show a 3D slice of it. " +
				"Turning it through 4D or moving the slice shows different cross-sections of the same object. Press Morph to change c."
	case SceneData:
		if g.mode == ModeSlice {
			return "A slab of your data",
				"Only rows with a similar value of the 4th column are drawn; the rest are faint. " +
					"Drag the slab along the gauge at the right to see how the other three columns change as the 4th one rises."
		}
		return "Your data in four dimensions",
			"Each dot is one row of the table. Three columns place it in ordinary 3D space, and the fourth sets its position along a hidden 4th axis. " +
				"Turning through 4D swaps which columns you can see. Press Start grand tour and watch for moments when the coloured groups pull apart. " +
				"Hover a dot to read its row."
	case SceneSpacetime:
		if g.mode == ModeSlice {
			return "One moment in time",
				"This is ordinary 3D space at a single instant: a slice through the spacetime picture. " +
					"Press Play to watch it move. The trails show where things just were. Switch back to Spacetime to see every moment at once."
		}
		return "Time as the 4th dimension",
			"Here the hidden axis is time. Each line is one object's entire history, called its worldline. " +
				"The bright part is the past, the faint part is the future, and the dots show the present moment. " +
				"Press Play to move the present forward, or drag the marker on the gauge at the right."
	}
	return "", ""
}

// buildStageUI lays out what floats over the stage: the welcome dialog, the
// shortcuts dialog, or the explanation card.
func (g *Game) buildStageUI() []widget {
	if g.fonts == nil {
		return nil
	}
	if g.showWelcome {
		return g.buildWelcome()
	}
	if g.showHelp {
		return g.buildHelp()
	}
	s := g.scale
	_, oy, sw, sh := g.stageRect()
	var ws []widget
	if g.showExplainer {
		title, body := g.explainer()
		cw := math.Min(390*s, sw-160*s)
		if cw < 220*s {
			return ws
		}
		txt := wrapText(body, g.fonts.body, cw-36*s)
		h := 18*s + 18*s + 26*s + float64(strings.Count(txt, "\n")+1)*g.fonts.body.size*1.5 + 16*s
		x, y := 24*s, oy+sh-50*s-h
		ws = append(ws,
			widget{kind: wBox, x: x, y: y, w: cw, h: h},
			widget{kind: wLabel, x: x + 18*s, y: y + 18*s, text: "WHAT YOU'RE SEEING"},
			widget{kind: wHeading, x: x + 18*s, y: y + 36*s, text: title},
			widget{kind: wText, x: x + 18*s, y: y + 62*s, w: cw - 36*s, text: txt},
			widget{kind: wButton, x: x + cw - 38*s, y: y + 10*s, w: 28 * s, h: 28 * s, icon: "close", variant: vGhost,
				tip: "Hide this explanation (press I to bring it back)", onClick: func() { g.setExplainer(false) }},
		)
	} else {
		ws = append(ws, widget{kind: wButton, x: 24 * s, y: oy + sh - 50*s - 34*s, w: 200 * s, h: 32 * s, text: "What am I looking at?",
			variant: vSecondary, tip: "Show a short explanation of the current view", onClick: func() { g.setExplainer(true) }})
	}
	return ws
}

// buildWelcome lays out the introduction shown on first launch.
func (g *Game) buildWelcome() []widget {
	s := g.scale
	W, H := float64(g.w), float64(g.h)
	cw := math.Min(800*s, W-40*s)
	pad, gap := 32*s, 12*s
	iw := cw - 2*pad
	intro := wrapText(welcomeIntro, g.fonts.body, iw)
	introH := float64(strings.Count(intro, "\n")+1) * g.fonts.body.size * 1.5
	cardH := 100 * s
	bh := 38 * s
	total := pad + 22*s + 40*s + introH + 24*s + 2*cardH + gap + 24*s + 22*s + 20*s + bh + pad
	x0, y0 := (W-cw)/2, math.Max(16*s, (H-total)/2)
	ws := []widget{{kind: wModal, x: x0, y: y0, w: cw, h: total}}
	y := y0 + pad
	ws = append(ws, widget{kind: wIcon, x: x0 + pad, y: y - 2*s, w: 22 * s, h: 22 * s, icon: "logo"})
	ws = append(ws, widget{kind: wLabel, x: x0 + pad + 32*s, y: y + 3*s, text: "FOURFOLD"})
	y += 30 * s
	ws = append(ws, widget{kind: wTitle, x: x0 + pad, y: y, text: "See into the fourth dimension"})
	y += 40 * s
	ws = append(ws, widget{kind: wText, x: x0 + pad, y: y, w: iw, text: intro})
	y += introH + 24*s
	cw2 := (iw - gap) / 2
	for i, c := range welcomeCards {
		ws = append(ws, widget{
			kind: wCard, x: x0 + pad + float64(i%2)*(cw2+gap), y: y + float64(i/2)*(cardH+gap), w: cw2, h: cardH,
			text: c.title, right: c.desc,
			onClick: func() { g.setScene(c.scene); g.showWelcome = false },
		})
	}
	y += 2*cardH + gap + 24*s
	ws = append(ws, widget{kind: wText, x: x0 + pad, y: y, w: iw, text: mouseHint + "  ·  / for shortcuts", mono: true})
	y += 22*s + 20*s
	startup := "Show at startup: on"
	if g.prefs.HideWelcome {
		startup = "Show at startup: off"
	}
	ws = append(ws,
		widget{kind: wButton, x: x0 + pad, y: y, w: 200 * s, h: bh, text: startup, variant: vSecondary,
			tip: "Choose whether this introduction opens when the app starts", onClick: func() {
				g.prefs.HideWelcome = !g.prefs.HideWelcome
				g.savePrefs()
			}},
		widget{kind: wButton, x: x0 + cw - pad - 180*s, y: y, w: 180 * s, h: bh, text: "Start exploring", variant: vPrimary,
			onClick: func() { g.showWelcome = false }},
	)
	return ws
}

// drawTooltip shows the hovered control's explanation after a short pause.
func (g *Game) drawTooltip(dst *ebiten.Image) {
	if g.tipText == "" || g.frame-g.tipSince < 25 || g.dragging || g.activeSlider != nil {
		return
	}
	g.flushAll()
	s := g.scale
	f := g.fonts.body
	txt := wrapText(g.tipText, f, 280*s)
	lines := float64(strings.Count(txt, "\n") + 1)
	w := 0.0
	for _, l := range strings.Split(txt, "\n") {
		w = math.Max(w, advance(l, f))
	}
	w += 24 * s
	h := lines*f.size*1.5 + 18*s
	mx, my := ebiten.CursorPosition()
	x, y := float64(mx)-w-14*s, float64(my)+18*s
	if x < 8*s {
		x = float64(mx) + 14*s
	}
	if y+h > float64(g.h)-8*s {
		y = float64(my) - h - 12*s
	}
	g.card(dst, x, y, w, h, 7*s, colRaised)
	g.text(dst, txt, f, x+12*s, y+9*s, colInk, text.AlignStart)
	g.flushAll()
}
