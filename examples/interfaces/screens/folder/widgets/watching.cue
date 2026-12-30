// What you were watching, from Jellyfin (media.resume, the same capability
// the phone's Videos app reads).
title: "Carry on watching"
size: [4, 1]
live: ["resume"]
tap: "videos"
view: {
	root: "top"
	components: [
		{id: "top", component: "Row", align: "between", children: ["words", "go"]},
		{id: "words", component: "Column", children: ["what", "left"]},
		{id: "what", component: "Text", style: "title", text: "{/resume/media/0/name}"},
		{id: "left", component: "Text", style: "small", text: "{/resume/media/0/left} left"},
		{
			id: "go"
			component: "Button"
			label: "Play on TV"
			action: {event: {name: "play", context: {id: "{/resume/media/0/id}", title: "{/resume/media/0/name}"}}}
		},
	]
}
