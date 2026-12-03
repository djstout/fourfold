# Fourfold

A desktop app for seeing four dimensions, written in Go with [Ebitengine](https://ebitengine.org).
It has four modes:

| Mode | What it shows | What it's for |
| --- | --- | --- |
| **4D shapes** | The regular 4D polytopes (5-cell, tesseract, 16-cell, 24-cell) as 3D shadows or slices | Building intuition for 4D geometry |
| **4D fractal** | A quaternion Julia set (q → q² + c), ray-marched live on the GPU | Exploring a true 4D fractal through its 3D slices |
| **4D data** | Any CSV file as a 4D scatter plot you can rotate, slice and inspect | Finding clusters and patterns that span four variables |
| **Spacetime** | Moving objects as worldlines, with the 4th axis as time | Teaching motion, orbits, light cones and collisions |

Colour on the 4th axis runs from cyan (kata, −w) to magenta (ana, +w), using Charles Hinton's names for its two directions.

## Getting started

The first time you open the app, a welcome screen explains the one idea behind everything:
you can't see a 4D object directly, only its **shadow** or the **slice** where it crosses our space.
Pick one of the four modes from there.

Help while you explore:
- **What am I looking at?** A card in the corner explains the current view in plain language and updates as you change mode. Close it with × and bring it back with `I`.
- **Tooltips:** rest the mouse on any button or slider to see what it does.
- **The w gauge** on the right of the picture shows the 4th dimension. Drag its marker to move the slice (or time). Clicking it in a shadow view switches to slicing.
- **Rotation planes** are hidden by default. The simple controls are one spin-speed slider plus Pause and Reset. "Show rotation planes" opens fine control over all six.
- **Welcome screen** and **Keyboard shortcuts** buttons sit at the bottom of the panel.

Your choices for the welcome screen and the explanation card are saved in
`~/Library/Application Support/fourfold/prefs.json` (on macOS).

## Run

```sh
go run ./cmd/fourfold
# or build a binary
go build -o fourfold ./cmd/fourfold && ./fourfold
```

## Builds for every platform

```sh
scripts/build-all.sh
```

This writes the following to `dist/`:

| File | Platform |
| --- | --- |
| `Fourfold-macOS.zip` | macOS app, universal (Apple silicon and Intel in one app) |
| `fourfold-macos-arm64` | macOS, Apple silicon |
| `fourfold-macos-amd64` | macOS, Intel |
| `fourfold-windows-amd64.exe` | Windows, x86-64 |
| `fourfold-linux-amd64` | Linux, x86-64 |

It runs on a Mac with Go and the Xcode command-line tools. The Linux build also needs Docker,
because Ebitengine links against the Linux OpenGL and X11 libraries. On Linux the app needs
an X11 or XWayland desktop with OpenGL (on Debian and Ubuntu: `libgl1` and `libx11-6`).

The macOS app is signed ad hoc, so it opens on the Mac that built it. On another Mac,
right-click it and choose Open the first time; sharing it without that step needs an Apple
Developer ID. Windows may also show a SmartScreen warning for an unsigned app.

### macOS app only

```sh
scripts/build-mac.sh
open build/Fourfold.app    # or drag it into Applications
```

Run as an app, it saves screenshots, recordings and views to `~/Documents/Fourfold/`.
Run from a terminal, it saves them to the current folder.

## Layout

- **Toolbar** (top): the four modes as tabs, plus Screenshot, Record GIF, Video frames, Save view and Help.
- **Stage** (centre): the picture, with the w gauge on its right and the legend below it.
- **Settings panel** (right): controls for the current mode, the view, and motion.
- **Status bar** (bottom): hints and messages on the left, and a technical readout with the frame rate on the right.

## 4D data explorer

Drop a `.csv` (or tab- or semicolon-separated) file onto the window, or start with `-data file.csv`.
Map any four numeric columns to x, y, z and w, and colour points by a text column (such as a category) or a numeric one.

- **Axis lines** show where each column points in the current rotation. An axis that looks short is
  mostly turned into the hidden w direction. Its label disappears once it points almost straight into w.
- **Grand tour** rotates through all six planes at unrelated speeds. Watch for moments when groups separate.
  This technique comes from statistics (Asimov, 1985).
- **Slab** shows only the rows whose w value is near the slab centre. Sweep it through to see how the
  other three variables change as the fourth one changes.
- Hover a point to see its row. Click to pin it, and click empty space to unpin.
- Rows with missing values in the chosen columns are hidden, and the header says how many.

Bundled samples:
- **Iris flowers**: 150 flowers, 4 measurements, 3 species. R. A. Fisher (1936), from the
  [UCI Machine Learning Repository](https://archive.ics.uci.edu/dataset/53/iris) (CC BY 4.0).
- **Palmer penguins**: 344 penguins, 4 body measurements, 3 species. Gorman, Williams & Fraser (2014),
  from the [palmerpenguins](https://allisonhorst.github.io/palmerpenguins/) package (CC0).

## Spacetime

Each scenario has two views. **Spacetime** shows every object's whole history at once. **3D at time t**
shows ordinary space at one moment, which is a slice through spacetime. Press Play to move time forward.

- **Earth and Moon**: orbits become helices.
- **Bouncing ball**: the worldline is the familiar height-time graph.
- **Light cone**: a flash's light sweeps out a cone. Each observer learns about the flash only once
  their worldline enters the cone.
- **Crossing cars**: the paths cross but the worldlines don't, so the cars never collide.

## Export

Everything goes into `exports/` and `scenes/` next to where you run the app.

| | Button | Key | Output |
| --- | --- | --- | --- |
| Screenshot | Screenshot | P | full-resolution PNG of the stage (no panel) |
| GIF | Record GIF | G | 720 px wide, 20 fps, up to 15 s |
| Video frames | Record frames | Shift-G | numbered PNGs at 30 fps, up to 1920 px wide |
| Scene | Save scene | ⌘S / Ctrl-S | JSON with the mode, rotation, camera, slice and data settings |

Reopen a scene by dropping its `.json` onto the window, or with `-scene file.json`. Scenes made from
your own CSV include a copy of the data, so you can share them.

Turn recorded frames into a video with ffmpeg:

```sh
ffmpeg -framerate 30 -i exports/frames-XXXX/frame-%05d.png -pix_fmt yuv420p tesseract.mp4
```

### Scripted exports

Recording can run without touching the window. This is useful for slides or for batch-producing animations:

```sh
./fourfold -scene scenes/my-view.json -record gif -seconds 8
./fourfold -sample penguins -tour -record frames -seconds 20
./fourfold -scenario 3 -record gif -seconds 10
```

## Command-line flags

| Flag | Meaning |
| --- | --- |
| `-show shapes\|fractal\|data\|spacetime` | starting mode |
| `-shape 1..4` | starting polytope (5 = fractal) |
| `-preset 1..6` | fractal preset |
| `-scenario 1..4` | spacetime scenario |
| `-sample iris\|penguins` / `-data file.csv` | open a dataset |
| `-scene file.json` | open a saved scene |
| `-mode shadow\|slice`, `-slice w`, `-tour` | starting view |
| `-record gif\|frames`, `-seconds N` | record, then quit |
| `-shot file.png` | save a picture of the whole window after 2 s, then quit |
| `-welcome` | show the welcome screen even when other flags are given |
| `-cpuprofile file` | write a CPU profile (performance work); set `FOURFOLD_FPS=1` to log the frame rate |

## Controls

Press `/` in the app for the full list.

| Input | Action |
| --- | --- |
| Drag / Shift-drag or right-drag | turn the viewpoint / turn the object through 4D |
| Scroll | zoom (scrolls the panel when the cursor is over it) |
| 1–4, 5, 6, 7 | polytopes, fractal, data, spacetime |
| V or Tab | switch between the two views |
| ↑ ↓ / Enter | move the slice or time / sweep or play |
| Q/A, W/S, E/D | XW, YW, ZW rotation speed |
| 0 / R / Space | stop rotation / reset / pause |
| `,` `.` | previous / next fractal preset or scenario |
| M / T | morph the fractal / grand tour of the data |
| `[` `]` | w distance (shapes) or slab thickness (data) |
| K | switch dragging between viewpoint and object |
| H / F | hide panel / fullscreen |

## Code

```
cmd/fourfold/         entry point: command-line flags
internal/geom/        4D vectors, rotation, the regular polytopes, slicing
internal/dataset/     CSV loading and the bundled samples (samples/)
internal/spacetime/   the worldline examples
internal/assets/      IBM Plex fonts (SIL Open Font License, fonts/LICENSE.txt)
internal/app/         the app: state and input, rendering, UI, recording, saved views
scripts/              build-mac.sh, build-all.sh
```

Inside `internal/app`:

- `run.go`: start-up options and window setup
- `game.go`: state and input
- `render.go`: drawing the shapes, data and spacetime views
- `fractal.go`: the quaternion Julia set (a Kage ray-marching shader), presets and morphing
- `chrome.go`: toolbar, status bar, stage heading, w gauge, legend, shortcuts dialog, text helpers
- `ui.go`: settings panel and widgets, cached as an image between changes
- `onboarding.go`: welcome screen, explanation card, tooltips, saved preferences
- `theme.go`: colours, rounded shapes, line icons
- `batch.go`: draws all lines and dots in one anti-aliased GPU call per layer, which keeps every mode at 60 fps
- `recorder.go`: GIF and PNG-sequence recording on background goroutines
- `scene.go`: saving and opening views as JSON
- `icon.go`: the app icon (written as a macOS .iconset by `-write-iconset`)
- `paths.go`: where exports and saved views go

Run the tests with `go test ./...`. They cover the geometry (vertex, edge and face counts,
the Euler characteristic, slicing, rotation), CSV parsing, saved views, the spacetime physics,
the GIF palette and the font glyphs.
