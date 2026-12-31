// Where the live values on these screens come from: each is a capability read,
// asked again every so often. Widgets and rows name them (live: ["alerts"],
// from: "resume"). A source whose plugin isn't on the Pi stays empty, and
// whatever uses it stays off the screen. `keep` leaves out items whose field
// isn't one of those listed.
resume: {read: "media.resume", with: {limit: 12}, every: 60000}
latest: {read: "media.latest", with: {limit: 40}, keep: {type: ["movie", "series"]}, every: 300000}
// The whole library, A to Z.
films: {read: "media.list", with: {type: "movie", limit: 1000}, every: 900000}
shows: {read: "media.list", with: {type: "series", limit: 1000}, every: 900000}
alerts: {read: "alert.list", every: 30000}
devices: {read: "device.list", every: 60000}
