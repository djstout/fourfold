package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"fourfold/internal/dataset"
	"fourfold/internal/geom"
	"fourfold/internal/spacetime"
)

// sceneAppID marks a JSON file as a saved Fourfold view. Files saved before the
// app was renamed carry the old name and still open.
const (
	sceneAppID       = "fourfold"
	legacySceneAppID = "tesseract-window"
)

// SceneFile is a saved view: everything needed to return to exactly the same picture.
type SceneFile struct {
	App       string     `json:"app"`
	Version   int        `json:"version"`
	Scene     string     `json:"scene"` // shapes, fractal, data, spacetime
	View      string     `json:"view"`  // shadow, slice
	Shape     string     `json:"shape,omitempty"`
	Angles    [6]float64 `json:"angles"` // XY XZ YZ XW YW ZW, radians
	Speeds    [6]float64 `json:"speeds"`
	Yaw       float64    `json:"yaw"`
	Pitch     float64    `json:"pitch"`
	Zoom      float64    `json:"zoom"`
	WDistance float64    `json:"wDistance"`
	Slice     float64    `json:"slice"`
	Playing   bool       `json:"playing"`
	Julia     *struct {
		Preset int        `json:"preset"`
		C      [4]float64 `json:"c"`
		Morph  bool       `json:"morph"`
	} `json:"julia,omitempty"`
	Data *struct {
		Source  string    `json:"source"`
		Name    string    `json:"name"`
		CSV     string    `json:"csv,omitempty"` // embedded copy for files that aren't bundled samples
		Axes    [4]string `json:"axes"`
		ColorBy string    `json:"colorBy"`
		Slab    float64   `json:"slab"`
	} `json:"data,omitempty"`
	Spacetime *struct {
		Scenario string `json:"scenario"`
	} `json:"spacetime,omitempty"`
}

var sceneNames = map[SceneKind]string{ScenePolytope: "shapes", SceneFractal: "fractal", SceneData: "data", SceneSpacetime: "spacetime"}
var shapeKeys = map[geom.ShapeKind]string{geom.Cell5: "5-cell", geom.Tesseract: "tesseract", geom.Cell16: "16-cell", geom.Cell24: "24-cell"}

func (g *Game) toSceneFile() SceneFile {
	sf := SceneFile{
		App: sceneAppID, Version: 1, Scene: sceneNames[g.scene], View: "shadow",
		Shape: shapeKeys[g.shape.Kind], Angles: g.angle, Speeds: g.speed,
		Yaw: g.yaw, Pitch: g.pitch, Zoom: g.zoom, WDistance: g.d4, Slice: g.slice, Playing: g.playing,
	}
	if g.mode == ModeSlice {
		sf.View = "slice"
	}
	switch g.scene {
	case SceneFractal:
		sf.Julia = &struct {
			Preset int        `json:"preset"`
			C      [4]float64 `json:"c"`
			Morph  bool       `json:"morph"`
		}{g.juliaIdx, g.juliaC, g.morph}
	case SceneData:
		if g.data != nil {
			d := g.data
			sf.Data = &struct {
				Source  string    `json:"source"`
				Name    string    `json:"name"`
				CSV     string    `json:"csv,omitempty"`
				Axes    [4]string `json:"axes"`
				ColorBy string    `json:"colorBy"`
				Slab    float64   `json:"slab"`
			}{Source: d.Source, Name: d.Name, Slab: g.slab}
			if !strings.HasPrefix(d.Source, "sample:") {
				sf.Data.CSV = string(d.CSV)
			}
			for i, c := range g.dataCols {
				if c >= 0 {
					sf.Data.Axes[i] = d.Columns[c]
				}
			}
			if g.colorCol >= 0 {
				sf.Data.ColorBy = d.Columns[g.colorCol]
			}
		}
	case SceneSpacetime:
		sf.Spacetime = &struct {
			Scenario string `json:"scenario"`
		}{spacetime.Scenarios[g.scenarioIdx].Name}
	}
	return sf
}

// SaveScene writes the current view to scenes/scene-<time>.json and returns the path.
func (g *Game) SaveScene() (string, error) {
	if err := os.MkdirAll(sceneDir(), 0o755); err != nil {
		return "", err
	}
	b, err := json.MarshalIndent(g.toSceneFile(), "", "  ")
	if err != nil {
		return "", err
	}
	path := filepath.Join(sceneDir(), "scene-"+time.Now().Format("20060102-150405")+".json")
	return path, os.WriteFile(path, b, 0o644)
}

// LoadScene restores a saved view from JSON.
func (g *Game) LoadScene(b []byte) error {
	var sf SceneFile
	if err := json.Unmarshal(b, &sf); err != nil {
		return fmt.Errorf("not a valid scene file: %w", err)
	}
	if sf.App != sceneAppID && sf.App != legacySceneAppID {
		return fmt.Errorf("this JSON file is not a saved Fourfold view")
	}
	var kind SceneKind = -1
	for k, n := range sceneNames {
		if n == sf.Scene {
			kind = k
		}
	}
	if kind < 0 {
		return fmt.Errorf("unknown scene type %q", sf.Scene)
	}

	switch kind {
	case ScenePolytope:
		for k, n := range shapeKeys {
			if n == sf.Shape {
				g.setShape(k)
			}
		}
		g.setScene(ScenePolytope)
	case SceneFractal:
		g.setScene(SceneFractal)
		if j := sf.Julia; j != nil {
			if j.Preset >= 0 && j.Preset < len(JuliaPresets) {
				g.juliaIdx = j.Preset
			}
			g.juliaC, g.morph, g.morphT = j.C, j.Morph, float64(g.juliaIdx)
		}
	case SceneData:
		dd := sf.Data
		if dd == nil {
			return fmt.Errorf("scene has no data settings")
		}
		var d *dataset.Dataset
		var err error
		switch {
		case strings.HasPrefix(dd.Source, "sample:"):
			d, err = dataset.LoadSample(strings.TrimPrefix(dd.Source, "sample:"))
		case dd.CSV != "":
			d, err = dataset.ParseCSV(dd.Name+".csv", []byte(dd.CSV))
			if d != nil {
				d.Name, d.Source = dd.Name, dd.Source
			}
		default:
			err = fmt.Errorf("scene does not include its data")
		}
		if err != nil {
			return err
		}
		g.setDataset(d)
		g.setScene(SceneData)
		for i, name := range dd.Axes {
			g.dataCols[i] = -1
			if name != "" {
				g.dataCols[i] = d.ColumnIndex(name)
			}
		}
		g.colorCol = -1
		if dd.ColorBy != "" {
			g.colorCol = d.ColumnIndex(dd.ColorBy)
		}
		if dd.Slab > 0 {
			g.slab = dd.Slab
		}
	case SceneSpacetime:
		if st := sf.Spacetime; st != nil {
			for i, s := range spacetime.Scenarios {
				if s.Name == st.Scenario {
					g.scenarioIdx = i
				}
			}
		}
		g.setScene(SceneSpacetime)
		g.sweep = false
	}

	g.mode = ModeShadow
	if sf.View == "slice" {
		g.mode = ModeSlice
	}
	g.angle, g.speed = sf.Angles, sf.Speeds
	g.yaw, g.pitch, g.zoom = sf.Yaw, sf.Pitch, sf.Zoom
	if g.zoom <= 0 {
		g.zoom = 1
	}
	if sf.WDistance > 0 {
		g.d4 = sf.WDistance
	}
	g.slice, g.playing = sf.Slice, sf.Playing
	g.touring = false
	return nil
}
