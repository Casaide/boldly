// A tablet on the kitchen counter: Boldly's home, made for a bigger screen
// and more than one person. Touch, like the phone.
kind: "tablet"
title: "Kitchen iPad"
clock: {show: true, hours: 24}
date: true
widgets: ["today", "alerts", "music", "lights", "watching"]
// Not phone apps: things on the Pi, each a file-made app or a routine.
dock: [
	{label: "Videos", view: "videos", glyph: "play"},
	{label: "Music", widget: "music", glyph: "note"},
	{label: "Lights", widget: "lights", glyph: "bulb"},
	{label: "Ask", agent: true, glyph: "spark"},
]
