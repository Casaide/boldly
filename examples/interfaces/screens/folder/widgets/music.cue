title: "Music"
live: ["music"]
tap: "@music"
view: {
	root: "m"
	components: [
		{id: "m", component: "Column", children: ["now", "start"]},
		{
			id: "now"
			component: "Row"
			align: "between"
			children: ["words", "buttons"]
			hide: {path: "/music/fresh"}
		},
		{id: "words", component: "Column", children: ["was", "t", "a"]},
		{
			id: "was"
			component: "Text"
			style: "label"
			text: "Last played"
			show: {path: "/music/none"}
		},
		{
			id: "t"
			component: "Text"
			style: "title"
			text: {path: "/music/title"}
		},
		{
			id: "a"
			component: "Text"
			style: "small"
			text: {path: "/music/artist"}
		},
		{id: "buttons", component: "Row", children: ["play", "next"]},
		{
			id: "play"
			component: "Button"
			label: {path: "/music/toggle"}
			action: {
				event: {
					name: "media"
					context: {do: "toggle"}
				}
			}
		},
		{
			id: "next"
			component: "Button"
			label: "Next"
			action: {
				event: {
					name: "media"
					context: {do: "next"}
				}
			}
			hide: {path: "/music/none"}
		},
		{
			id: "start"
			component: "Column"
			children: ["pick", "apps"]
			show: {path: "/music/fresh"}
		},
		{
			id: "pick"
			component: "Text"
			style: "title"
			text: "Start some music"
		},
		{
			id: "apps"
			component: "Row"
			children: {componentId: "app", path: "/music/apps"}
		},
		{
			id: "app"
			component: "App"
			app: {path: "app"}
			label: false
		},
	]
}
