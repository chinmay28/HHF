// Package docs carries the investor guide into the binary, so the app can
// show it offline.
package docs

import _ "embed"

// Guide is the HHF2026 2027 investor guide of December 24, 2026
// ("Momentum 25"), as a PDF.
//
//go:embed HHF2026-Momentum25-Investor-Guide.pdf
var Guide []byte

// Review is the 2027 fund review: why orders use QQQM and GLDM. It was
// written for the 70/30 stock mix the momentum sleeve replaced, and its
// monthly returns are that portfolio's.
//
//go:embed HHF2026-2027-Fund-Review.pdf
var Review []byte
