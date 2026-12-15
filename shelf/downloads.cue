// Copies kept on this device, to watch with no connection. Download is offered on anything
// that plays here; Media lists what is downloaded.
name:    "downloads"
version: "0.1.0"
own:     true
summary: "Downloads on this device"

verbs: {
	"downloads.add": {title: "Download", tier: "act", params: {
		id:     string & =~"^[A-Za-z0-9_-]{1,64}$"
		src:    string & =~"^/[^\\s?#]{1,300}\\.m3u8$"
		title?: string & =~"^.{0,200}$"
		image?: string & =~"^/[^\\s]{0,400}$"
		type?:  "movie" | "episode" | "video" | "music"
	}}
	"downloads.list": {title: "Downloaded", tier: "read", shape: "list", result: "media", items: "media", params: {}}
	"downloads.remove": {title: "Remove download", tier: "act", danger: true, params: id: string & =~"^[A-Za-z0-9_-]{1,64}$"}
}
