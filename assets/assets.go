// Package assets contains files embedded into the led_gen binary.
package assets

import _ "embed"

// MontserratExtraBold is a Cyrillic-capable display font used when
// render.font_path is empty. It is embedded so the binary can run from any
// directory.
//
//go:embed Montserrat-ExtraBold.ttf
var MontserratExtraBold []byte
