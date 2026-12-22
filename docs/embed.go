// Package docs carries the investor guide into the binary, so the app can
// show it offline.
package docs

import _ "embed"

// Guide is the HHF2026 2027 investor guide, as a PDF.
//
//go:embed HHF2026-QQQM70-VTI30-Investor-Guide.pdf
var Guide []byte

// Review is the 2027 fund review: why orders use QQQM and GLDM, and the
// strategy's monthly returns.
//
//go:embed HHF2026-2027-Fund-Review.pdf
var Review []byte
