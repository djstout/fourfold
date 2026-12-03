package main

import (
	"os"
	"path/filepath"
	"strings"
)

// outputBase is where screenshots, recordings and saved views go. Run from a
// terminal, that is the current folder. Run as a macOS app bundle, whose working
// folder is "/", it is ~/Documents/Fourfold.
func outputBase() string {
	if exe, err := os.Executable(); err == nil && strings.Contains(exe, ".app/Contents/MacOS/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, "Documents", "Fourfold")
		}
	}
	return "."
}

func exportDir() string { return filepath.Join(outputBase(), "exports") }
func sceneDir() string  { return filepath.Join(outputBase(), "scenes") }
