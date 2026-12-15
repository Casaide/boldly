// Package skins carries Boldly's themes inside the binary, so every Boldly can offer them in
// Settings, the phone app included.
package skins

import "embed"

// Phosphor is the green terminal theme: phosphor/skin.css (its look on the banks placement)
// and skin.js (its sounds).
//
//go:embed phosphor
var Phosphor embed.FS

// Boldly is Boldly's own look: boldly/layout.css (the banks placement every theme on the banks
// wears: where the stations, the bank and the alerts sit), boldly/skin.css (the forward cut,
// its palette and Barlow Condensed) and skin.js (its sounds).
//
//go:embed boldly
var Boldly embed.FS

// Neon is a modern teal look: neon/skin.css (thin glowing lines on a dark grid) and skin.js (its
// sounds), on the banks placement.
//
//go:embed neon
var Neon embed.FS
