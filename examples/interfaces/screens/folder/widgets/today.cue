title: "Today"
size: [4, 2]
live: ["time", "calendar"]
view: {
	root: "top"
	components: [
		{
			id: "top"
			component: "Column"
			children: ["day", "list", "free", "open"]
		},
		{
			id: "day"
			component: "Text"
			style: "label"
			text: "{/time/day} {/time/date}"
		},
		{
			id: "list"
			component: "List"
			children: {componentId: "ev", path: "/calendar/soon"}
		},
		{
			id: "ev"
			component: "Row"
			align: "between"
			children: ["what", "when"]
		},
		{
			id: "what"
			component: "Text"
			style: "title"
			text: {path: "title"}
		},
		{
			id: "when"
			component: "Text"
			style: "title"
			text: {path: "when"}
		},
		{
			id: "free"
			component: "Text"
			style: "title"
			text: "Nothing in the next 24 hours"
			show: {path: "/calendar/empty"}
		},
		{
			id: "open"
			component: "Button"
			label: "Open calendar"
			action: {
				event: {
					name: "open"
					context: {app: "@calendar"}
				}
			}
			show: {path: "/calendar/empty"}
		},
	]
}
full: {
	root: "all"
	components: [
		{
			id: "all"
			component: "Column"
			children: ["list", "none", "cal"]
		},
		{
			id: "list"
			component: "List"
			children: {componentId: "ev", path: "/calendar/events"}
		},
		{
			id: "ev"
			component: "Column"
			children: ["ev-top", "ev-where", "ev-go"]
		},
		{
			id: "ev-top"
			component: "Row"
			align: "between"
			children: ["ev-what", "ev-when"]
		},
		{
			id: "ev-what"
			component: "Text"
			style: "body"
			text: {path: "title"}
		},
		{
			id: "ev-when"
			component: "Text"
			style: "small"
			text: {path: "when"}
		},
		{
			id: "ev-where"
			component: "Text"
			style: "small"
			text: {path: "where"}
			show: {path: "where"}
		},
		{
			id: "ev-go"
			component: "Row"
			children: ["ev-dir", "ev-map"]
			show: {path: "where"}
		},
		{
			id: "ev-dir"
			component: "Button"
			label: "Directions"
			action: {
				event: {
					name: "directions"
					context: {
						to: {path: "where"}
						name: {path: "title"}
					}
				}
			}
		},
		{
			id: "ev-map"
			component: "Button"
			label: "Open in maps"
			action: {
				event: {
					name: "map"
					context: {
						to: {path: "where"}
						name: {path: "title"}
					}
				}
			}
		},
		{
			id: "none"
			component: "Text"
			style: "body"
			text: "Nothing in the next 24 hours."
			show: {path: "/calendar/empty"}
		},
		{
			id: "cal"
			component: "Button"
			label: "Open calendar"
			action: {
				event: {
					name: "open"
					context: {app: "@calendar"}
				}
			}
		},
	]
}
