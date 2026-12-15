// Boldly's own notices: what a routine tells you ("Tell me" in the composer). A notice stays
// on the alert bar until it is cleared; the routine tells once until its condition clears.
name:    "notice"
version: "0.1.0"
own:     true
summary: "What your routines tell you"

entities: notice: {label: "title", sub: "text", value: "${at|ago}", state: "warn"}

verbs: {
	"notice.tell": {title: "Tell me", tier: "act", params: {
		title: string & =~"^.{1,80}$"
		text?: string & =~"^.{0,400}$"
		// open: a Boldly path to open from the notice, e.g. "/disks".
		open?: string & =~"^/[^\\s]{0,200}$"
	}}
	"notice.list": {title: "Told", tier: "read", shape: "list", result: "notice", items: "notices", params: {}}
	"notice.clear": {title: "Clear", tier: "act", item: "id", on: "notice", params: id: string}
}

routines: notices: {
	name:  "notices"
	title: "Told"
	place: "bar"
	steps: [{call: "notice.list", title: "Told", as: "notices"}]
}
