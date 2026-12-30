// A screen on the wall, read from across the room and touched now and then.
// Big clock, what's next, and one suggestion a first tap arms and a second does.
kind: "wall"
title: "Hall screen"
clock: {show: true, hours: 24}
date: true
widgets: ["alerts", "today"]
suggest: true
// At night the lines go dark and slow, and the screen dims.
background: "strands/calm"
night: {from: "22:30", to: "06:30", background: "strands/calm-night"}
