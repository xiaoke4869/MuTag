// Run from the project root to restore the selected launcher artwork.
package main

import (
	"log"
	"os"
	"path/filepath"
)

func main() {
	outPath := "resources/icon.png"
	if len(os.Args) > 1 {
		outPath = os.Args[1]
	}

	icon, err := os.ReadFile("docs/icon-options/waveform/B-Coral.png")
	if err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(outPath, icon, 0o644); err != nil {
		log.Fatal(err)
	}
}
