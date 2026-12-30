// What your machines say: alerts from Netdata now, Ekho's machine chats
// later. Each row is the plugin's own words (label, value) and state.
title: "From your machines"
size: [4, 1]
live: ["alerts"]
view: {
	root: "top"
	components: [
		{id: "top", component: "Column", children: ["says", "list"]},
		{id: "says", component: "Text", style: "label", text: "{/alerts/says}"},
		{
			id: "list"
			component: "List"
			children: {componentId: "msg", path: "/alerts/items"}
		},
		{id: "msg", component: "Row", align: "between", children: ["text", "value"]},
		{id: "text", component: "Text", style: "title", text: {path: "label"}},
		{id: "value", component: "Text", style: "small", text: {path: "value"}},
	]
}
