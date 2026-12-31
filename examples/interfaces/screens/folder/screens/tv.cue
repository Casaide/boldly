// The TV: read from the sofa, driven by the remote's arrows and OK.
kind: "tv"
title: "Living room TV"
clock: {show: true, hours: 24}
date: true
// A machine that needs you gets one quiet line under the clock.
alerts: true
// Where a film plays: "here" on this screen, or a Jellyfin player by its name in device.list.
play: "here"
rows: [
	{title: "Carry on watching", from: "resume"},
	{title: "Before you start", routines: ["movie-time", "lights-low", "lights-off"]},
	{title: "New", from: "latest"},
	{title: "Films", from: "films"},
	{title: "Shows", from: "shows"},
]
