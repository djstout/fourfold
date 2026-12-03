package main

import (
	"testing"

	"golang.org/x/image/font/sfnt"
)

// The interface uses these symbols; each bundled font must have a glyph for them,
// or they render as empty boxes.
const specialRunes = "−→·×‹›²±…↑↓≈←"

func TestFontsCoverSymbols(t *testing.T) {
	for name, data := range map[string][]byte{"sans": fontSans, "sansMedium": fontSansMedium, "sansSemiBold": fontSansSemiBold, "mono": fontMono} {
		f, err := sfnt.Parse(data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var buf sfnt.Buffer
		for _, r := range specialRunes {
			if i, err := f.GlyphIndex(&buf, r); err != nil || i == 0 {
				t.Errorf("%s has no glyph for %q (U+%04X)", name, r, r)
			}
		}
	}
}
