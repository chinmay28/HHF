// Package docs carries the investor guide into the binary, so the app can
// show it offline.
package docs

import _ "embed"

// Guide is the HHF2026 2027 investor guide, as a PDF.
//
//go:embed HHF2026-QQQ70-VTI30-Investor-Guide.pdf
var Guide []byte
