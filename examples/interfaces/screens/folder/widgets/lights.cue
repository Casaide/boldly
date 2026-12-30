// Lights in the house, from whatever plugin knows them (Home Assistant, a
// Zigbee stick on the Pi...). Each row is a light; Switch is an act.
title: "Lights"
size: [2, 2]
live: ["lights"]
view: {
	root: "top"
	components: [
		{id: "top", component: "Column", children: ["says", "list"]},
		{id: "says", component: "Text", style: "label", text: "{/lights/on} on"},
		{
			id: "list"
			component: "List"
			children: {componentId: "row", path: "/lights/all"}
		},
		{id: "row", component: "Row", align: "between", children: ["name", "sw"]},
		{id: "name", component: "Text", style: "title", text: {path: "name"}},
		{
			id: "sw"
			component: "Button"
			label: {path: "switch"}
			action: {event: {name: "run", context: {verb: "light.switch", id: {path: "id"}}}}
		},
	]
}
