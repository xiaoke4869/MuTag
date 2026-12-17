// Package filecover updates the operating system's file-list artwork.
// Embedded metadata remains the portable source of the cover.
package filecover

// Snapshot preserves Finder's custom icon and resource fork for undo.
// Other platforms leave Attributes empty.
type Snapshot struct {
	Attributes map[string][]byte
}
