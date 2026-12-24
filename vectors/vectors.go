// Package vectors holds the files the web reader and the phone reader
// share, byte for byte.
package vectors

import _ "embed"

// Hyphenation is the rules for Nynorsk; see SPEC.md.
//
//go:embed hyphenation.json
var Hyphenation []byte
