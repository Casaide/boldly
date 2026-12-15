// radio: what a phone's Bluetooth scan finds around it, with signal strengths, so the
// composer's scan plot can be seen and tested without a phone. radio.off fails the way a
// switched-off radio does.
name:    "radio"
version: "0.1.0"
summary: "A made-up radio"
group:   "phone"
entities: radio: {label: "${name|or:address}", sub: "address", value: "${rssi} dBm", fixed: true
	fields: rssi: {kind: "signal", name: "signal", unit: "dBm"}}
verbs: {
	"radio.scan": {title: "Radios around", tier: "read", shape: "list", result: "radio", items: "devices", params: {}}
	"radio.off": {title: "A switched-off radio", tier: "read", result: "radio", items: "devices", params: {}}
}
