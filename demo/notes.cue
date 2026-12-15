name: "notes"
version: "0.1.0"
summary: "Made-up notes and lists"
entities: {
	"item": _present.entities["item"]
	"note": _present.entities["note"]
	"task": _present.entities["task"]
	"version": _present.entities["version"]
}
groups: {"media":["media","device","session"],"notes":["note","page","item","task"],"system":["alert","array","disk","link","metric","process","service","volume","notes"]}
verbs: {
	"task.list": {title: *"Tasks" | string, tier: "read", params: {"lists"?: [...string], "prefixes"?: [...string], "tags"?: [...string], "done"?: bool}} & _present.verbs["task.list"]
	"task.create": {title: *"Add task" | string, tier: "act", params: {"title": string, "list"?: string, "due"?: string, "tags"?: [...string], "attrs"?: {[string]: string}}} & _present.verbs["task.create"]
	"task.update": {title: *"Change task" | string, tier: "act", params: {"id": string, "title"?: string, "done"?: bool}} & _present.verbs["task.update"]
	"task.complete": {title: *"Tick task" | string, tier: "act", params: {"id": string}} & _present.verbs["task.complete"]
	"note.list": {title: *"Notes" | string, tier: "read", params: {"prefix"?: string, "recent"?: bool, "tags"?: [...string]}} & _present.verbs["note.list"]
	"note.get": {title: *"Note" | string, tier: "read", params: {"id": string}} & _present.verbs["note.get"]
	"note.create": {title: *"Write note" | string, tier: "act", params: {"id": string, "append"?: string, "body"?: string}} & _present.verbs["note.create"]
	"note.update": {title: *"Update note" | string, tier: "act", params: {"id": string, "append"?: string, "body"?: string}} & _present.verbs["note.update"]
	"page.create": {title: *"New list" | string, tier: "act", params: {"title": string, "folder"?: string}} & _present.verbs["page.create"]
	"item.list": {title: *"Items" | string, tier: "read", params: {"page": string}} & _present.verbs["item.list"]
	"item.add": {title: *"Add item" | string, tier: "act", wait: true, params: {"page": string, "text": string, "bullet"?: bool}} & _present.verbs["item.add"]
	"item.update": {title: *"Change item" | string, tier: "act", wait: true, params: {"id": string, "was": string, "text"?: string, "done"?: bool}} & _present.verbs["item.update"]
	"item.delete": {title: *"Delete item" | string, tier: "act", wait: true, params: {"id": string, "was": string}} & _present.verbs["item.delete"]
	"item.move": {title: *"Move item" | string, tier: "act", wait: true, params: {"id": string, "was": string, "dir": string}} & _present.verbs["item.move"]
	"page.versions": {title: *"Earlier versions" | string, tier: "read", params: {"page": string}} & _present.verbs["page.versions"]
	"page.restore": {title: *"Restore version" | string, tier: "act", params: {"page": string, "version": string, "expect"?: string}} & _present.verbs["page.restore"]
	"notes.check": {title: "Check", tier: "read", params: {}, shape: "card"}
}
keeps: list: _keeps.list
// How the demo's verbs and entities are presented: titles, shapes, pickers and field maps.
_present: {
	// The composer offers these as one key each: what you watch, what you write, the machine.
	groups: {
		media: ["media", "device", "session"]
		notes: ["note", "page", "item", "task"]
		system: ["alert", "array", "disk", "link", "metric", "process", "service", "volume"]
	}
	entities: {
		task: {label: "${title|plain:due}", sub: "list", done: "done", group: "list"}
		note: {label: "title", sub: "id", text: "body", markdown: true, value: "${modified|date}"
			children: {verb: "item.list", param: "page", title: "List", when: "${hint|in:list,checklist|if:yes:}"}
			more: [{verb: "page.versions", param: "page", title: "Earlier versions"}]}
		version: {label: "${at|ago}", sub: "preview", fixed: true}
		item: {label: "text", done: "done", dim: "${done|if:yes:}", fixed: true}
		media: {
			label: "title", sub: "${season|prefix:S}${episode|prefix: E} || ${collection} || ${album} || ${series|or:type}", value: "year", image: "image", text: "overview"
			picture: "picture"
			parent: {field: "parent", when: "${type|in:photo,video,episode|if:yes:}"}
			rows: [{label: "Taken", field: "${taken|date}"}, {label: "Place", field: "place"}, {label: "Album", field: "album"}, {label: "Camera", field: "camera"},
				{label: "Length", field: "${minutes|min}"}, {label: "Year", field: "year"},
				{label: "Watched", field: "${played|if:yes:no}", when: "${type|in:movie,series,season,episode,video,music|if:yes:}"}]
			play: {src: "stream", audio: "audio", subs: "subtitles", resume: "resume", length: "minutes"}
			children: {verb: "media.list", param: "parent", when: "${type|in:series,season,library,folder|if:yes:}"
				title: "${type|in:library,folder|if:Contents:} || ${type|is:series|if:Seasons:Episodes}"}
			words: ["film", "movie", "show", "episode"]
			fields: {
				played: {kind: "bool", yes: "watched", no: "not watched"}
				favourite: {kind: "bool", yes: "a favourite", no: "not a favourite"}
				year: {kind: "number", name: "year"}
			}
		}
		session: {label: "${series|or:title}", sub: "${user} on ${device}", value: "${progress|frac}", state: "state"}
		alert: {label: "${name|words}", sub: "info", value: "${value} ${unit}", state: "status", dim: "acked",
			rows: [{label: "Since", field: "${since|ago}"}, {label: "Acked", field: "${acked|if:yes:no}"}]}
		process: {label: "id", value: "${cpu}%"}
		metric: {label: "name", value: "${value}${unit}", state: "${value|atleast:75:warn:ok}"}
		device: {label: "name", sub: "${playing|or:client}", value: "${online|if:online:offline}", state: "${online|if:ok:off}", dim: "${online|if::yes}"
			words: ["screen", "tv"], fields: online: {kind: "bool", yes: "is on", no: "is off", noWords: ["off", "offline"]}}
		volume: {label: "label", sub: "${device} · ${size|bytes}", value: "${percent|pct} · ${avail|bytes} free", state: "${percent|atleast:90:warn:ok}"
			words: ["disk", "drive", "space"], fields: {percent: {kind: "percent", name: "full"}, avail: {kind: "bytes", name: "free"}}}
		check: {label: "name", value: "summary", state: "status", text: "info", pairs: "readings"
			fields: status: {kind: "state", good: "ok", yes: "is fine", no: "has a problem", noWords: ["failing", "stopped", "down", "broken"]}}
	}
	verbs: {
		"task.list": {shape: "tasks", result: "task", items: "tasks"}
		"task.create": {result: "task"}
		"task.update": {item: "id", result: "task", toggles: [{param: "done", field: "done", on: "Reopen", off: "Done"}]}
		"task.complete": {title: "Done", result: "task"}
		"note.list": {shape: "list", result: "note", items: "notes"}
		"note.get": {shape: "document", result: "note", item: "id", items: "note"}
		"note.create": {result: "note"}
		"note.update": {result: "note"}
		"page.create": {result: "note"}
		"item.list": {shape: "list", result: "item", items: "items"}
		"item.add": {title: "Add", on: "note", item: "page", when: "${hint|in:list,checklist|if:yes:}"}
		"item.update": {title: "Change", item: "id", row: true, fill: was: "${was}", edit: ["text"], undo: {verb: "page.restore", fill: {page: "${page}", version: "${id}", expect: "${after}"}}
			toggles: [{param: "done", field: "done", on: "Untick", off: "Tick", when: "${task|if:yes:}"}]}
		"item.move": {title: "Move", item: "id", row: true, fill: was: "${was}", undo: {verb: "page.restore", fill: {page: "${page}", version: "${id}", expect: "${after}"}}
			presets: [{param: "dir", value: "up", label: "↑", when: "${first|if::yes}"}, {param: "dir", value: "down", label: "↓", when: "${last|if::yes}"}]
			params: dir: "up" | "down"}
		"item.delete": {title: "Delete", item: "id", row: true, danger: true, fill: was: "${was}", undo: {verb: "page.restore", fill: {page: "${page}", version: "${id}", expect: "${after}"}}}
		"page.versions": {shape: "list", result: "version", items: "versions"}
		"page.restore": {title: "Restore", on: "version", item: "version", row: true, confirm: true, fill: page: "${page}", undo: {verb: "page.restore", fill: {page: "${page}", version: "${id}", expect: "${after}"}}}
		"media.latest": {shape: "list", result: "media", items: "media", params: limit?: int & >=1 & <=50}
		"media.list": {shape: "list", result: "media", items: "media", params: type?: "movie" | "series" | "episode" | "music" | "library"}
		"media.get": {shape: "card", result: "media", items: "mediaItem", item: "id"}
		"media.update": {item: "id", toggles: [
			{param: "played", field: "played", on: "Mark unwatched", off: "Mark watched", when: "${type|in:movie,series,season,episode,video,music|if:yes:}"},
			{param: "favourite", field: "favourite", on: "Remove from favourites", off: "Add to favourites"},
		]}
		"media.play": {item: "id", when: "${type|in:movie,series,season,episode,video,music|if:yes:}", pick: device: {from: "device.list", name: "Device", live: "online"}}
		"media.scan": {role: "admin", title: "Scan library for new files"}
		"device.list": {shape: "list", result: "device", items: "devices"}
		"volume.list": {role: "admin", shape: "list", result: "volume", items: "volumes"}
		"session.list": {shape: "list", result: "session", items: "sessions"}
		"session.pause": {title: "Pause", item: "id", row: true, when: "${state|is:playing|if:yes:}"}
		"session.unpause": {title: "Resume", item: "id", row: true, when: "${state|is:paused|if:yes:}"}
		"session.stop": {title: "Stop", item: "id", row: true, confirm: true}
		"metric.get": {role: "admin", shape: "card", result: "metric", items: "metric", params: name: "cpu" | "load" | "ram"}
		"metric.series": {role: "admin", shape: "chart", result: "metric", items: "series", params: name: "cpu" | "load" | "ram"}
		"alert.list": {role: "admin", shape: "list", result: "alert", items: "alerts"}
		"alert.update": {role: "admin", item: "id", row: true, toggles: [{param: "ack", field: "acked", on: "Unack", off: "Ack"}]
			choices: silenceHours: "Silence {}h", params: silenceHours?: 1 | 8 | 24}
		"alert.clear": {role: "admin", confirm: true}
		"disk.list": {role: "admin", shape: "list", result: "check", items: "checks"}
		"array.list": {role: "admin", shape: "list", result: "check", items: "checks"}
		"link.list": {role: "admin", shape: "list", result: "check", items: "checks"}
		"service.list": {role: "admin", shape: "list", result: "check", items: "checks"}
		"process.list": {role: "admin", shape: "list", result: "process", items: "processes"}
	}
}

// A list of tasks can keep a collection of anything: each item on it is a task carrying the
// item's id under the kind of item it is. Declared when tasks can be listed, added and ticked.
_keeps: list: {
	title:  "A list in Notes"
	read:   {call: "task.list", with: lists: ["${where}"]}
	ids:    "tasks.*.attrs.${on}"
	add:    {call: "task.create", with: {list: "${where}", title: "${item.label}", attrs: "${on}": "$item.id"}}
	remove: {call: "task.complete", with: id: "$entry.id"}
}

// The routines notes bring.
routines: notes: {
	name:  "notes"
	title: "Notes"
	place: "station"
	order: 6
	steps: [
		{call: "note.list", title: "Lists", as: "lists", with: prefix: "Lists/"},
		{call: "page.create", title: "New list", as: "newList", ask: ["title"]},
		{call: "task.list", title: "Inbox", as: "inbox", with: lists: ["Inbox"]},
		{call: "task.create", title: "Add to the inbox", as: "addInbox", with: list: "Inbox", ask: ["title"]},
		{call: "task.list", title: "Open tasks", as: "openTasks"},
		{call: "note.list", title: "Pages", as: "pages"},
		{call: "note.get", title: "Ideas", as: "ideas", with: id: "Ideas"},
		{call: "note.update", title: "Add an idea", as: "addIdea", with: id: "Ideas", ask: ["append"]},
	]
}
