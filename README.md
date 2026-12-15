<p align="center">
  <img src="docs/logo.svg" alt="boldly" width="640">
</p>

<p align="center">
  <b>Your routines and the things they reach, on any screen.</b><br>
  An experiment in interfaces an AI can extend while you're using them: plugins bring the capabilities, routines arrange them, and every screen draws the same thing.
</p>

<p align="center">
  <img alt="licence: Apache-2.0" src="https://img.shields.io/badge/licence-Apache--2.0-E8785A">
  <img alt="Go 1.26" src="https://img.shields.io/badge/go-1.26-5CC8C0">
  <img alt="built on Subroutine" src="https://img.shields.io/badge/built%20on-subroutine-F2B33D">
  <img alt="drawn on the server with htmx" src="https://img.shields.io/badge/drawn%20with-htmx-9DB2D9">
  <img alt="status: experimental" src="https://img.shields.io/badge/status-experimental-D9A0A6">
</p>

<p align="center">
  <img src="docs/composer.png" alt="The composer on a laptop: a draft routine at the top, keys for the verbs that fit next on the left, a ring of related verbs in the middle, and on the right a plot of the devices a radio scan found, by signal strength" width="880">
</p>

## Why this exists

Most of what we do on computers is reading something, deciding, and pressing something, and most of the effort of software goes into the screens in between. Those screens are made months ahead by people guessing what you'll want, and you can't change them, so you end up with forty apps that each do a bit of what you need, none of which talk to each other. Now that Claude can write a working plugin or a new view in a minute, that's an odd way to keep doing things. Boldly is an experiment in what an interface looks like when it can be extended on the spot, by you or by an AI, without anyone shipping a new app.

The bet is that it works if everything underneath is small, typed and visible. Every capability is a plugin verb ("list the films", "water the basil"), every screen is a routine made of those verbs (in [Subroutine](https://github.com/casaide/subroutine)), and the interface only ever has to draw verbs, their results, and routines of them. Add a plugin and its screens appear. Ask Claude for something new and what comes back is a plugin or a routine, both of which are checked before they run and can be opened up to see what they're made of.

The look comes from the same idea. Everything you can do sits in front of you as banks of keys, with the result in a bay beside them, which is borrowed from the control panels in films more than from apps. A UX person would tell you that's far too many buttons, and for an app designed once they'd be right, but when the controls are generated it matters more that you can see all of them, and see where each one leads, than that the screen looks tidy.

<p align="center">
  <img src="docs/phones.png" alt="Three phone screens: the home station with its keys and the alert bar, a film with a Play key and its details, and the machine station with an alert, drives and disks" width="880">
</p>

It also isn't trying to own you. The same routines run from a terminal with `sub`, on a phone Boldly can run inside the app itself, with your data kept there and servers only as something to sync with, and the plan is for plugins to reach into the apps and sites you already use rather than make you come to Boldly to learn yet another one.

A few rules came out of that, and the code sticks to them:

| Rule | What it means | Why |
| :-- | :-- | :-- |
| 🧱 **Stations are routines** | Every screen, the alert bar and every readout is a Subroutine routine, and every key on it is one step. | There's no second way to build a screen, so anything you see you can open, change, test and give to someone else, and Claude only has to learn one thing. |
| 🔌 **Plugins bring their screens** | A plugin's manifest says how its things look (a plant has a name, a spot and how wet it is) and can carry stations of its own. | Adding a capability is one drop into a folder, with nothing in Boldly to edit and no release to wait for. |
| 🖥️ **Drawn on the server** | Pages are HTML from Go, swapped in place with [htmx](https://htmx.org), with a little JS only where there's no way round it. | One renderer serves a phone, a laptop and a wall panel, and the server knows every slot before it draws, so nothing jumps about as it loads. |
| 📴 **Sources can be away** | A plugin that can't reach its system says so (exit 75), and Boldly shows the last answer with its time and holds presses until it's back. | In a house something is always switched off; a broken NAS shouldn't take the TV remote down with it. |
| 🎨 **Many themes, one layout** | Themes are CSS over one fixed placement of banks and keys, and each person picks their own. | A theme can't break a screen, so trying a new look costs nothing, and you can keep a private one in your own binary. |
| 👥 **People come from the network** | With people configured, who's asking comes from [Tailscale](https://tailscale.com), and each verb says who may use it. | No passwords for Boldly to keep, and a shared screen can switch person by confirming on your phone. |

## Try it

```
go run github.com/casaide/boldly/cmd/boldly@latest
```

and open <http://127.0.0.1:8787>. It starts with a demo house of made-up plugins (a film library, a notes app, a machine with a nearly full disk and a failed backup, and a radio that finds nearby devices), so there's something to press. `-demo=false` leaves them out, and `-skin neon` or `-skin phosphor` changes the look everyone starts on.

<p align="center">
  <img src="docs/themes.png" alt="The same home station in three themes: Boldly in terracotta, teal and rose on warm black, Neon, and green Phosphor" width="880">
</p>

## A plugin is a few lines of anything

Plugins are [Subroutine plugins](https://github.com/casaide/subroutine#a-plugin-is-a-few-lines-of-anything): an executable that prints its manifest when asked and otherwise answers one JSON call. Boldly reads a little more from the same manifest, namely how each kind of thing looks and which stations the plugin brings. This is the top of [`examples/plugins/plants`](examples/plugins/plants), which is shell:

```cue
name: "plants", version: "0.1.0"
entities: plant: {
	label: "name", sub: "spot", value: "${moisture|pct} wet"
	state: "${moisture|atleast:30:ok:warn}"
	fields: moisture: {kind: "percent", name: "wet"}
}
verbs: {
	"plant.list":  {title: "Plants", tier: "read", result: "plant", shape: "list", items: "plants", params: {}}
	"plant.water": {title: "Water", tier: "act", item: "id", row: true, params: id: string}
}
routines: plants: {
	name: "plants", title: "Plants", place: "station"
	steps: [{call: "plant.list", title: "Plants", as: "plants"}]
}
```

Point Boldly at the folder and there's a Plants station, with the dry basil flagged and a Water key on every row, because `plant.water` takes a plant's `id` and says it's an act:

```
go run github.com/casaide/boldly/cmd/boldly@latest -plugins examples/plugins
```

<p align="center">
  <img src="docs/plants.png" alt="The Plants station on a phone before and after: first WARN with the basil at 22% wet, then OK with a note saying Water was done and the basil at 90%" width="640">
</p>

The plants are made up, as you'd expect, and [a test](cmd/boldly/main_test.go) keeps this example working.

**Why does the plugin describe its own look?** Because the renderer shouldn't need to know what a plant is. It knows lists, cards, charts, documents, states and keys, and the manifest maps a plant onto those, so a plugin Claude writes this afternoon gets the same treatment as the demo's films. The fields (`moisture` is a percent called "wet") are also what lets the composer and the readouts say "Basil is 22% wet" rather than dumping JSON.

**Why can a plugin carry stations?** So that installing it is the whole job. Before this, adding a source meant a plugin, a routine file and an edit to a list of stations, and it's very easy to do two of the three.

## Building on the phone

The composer is where routines get made without typing. The draft runs along the top in the same one-line syntax `sub say` prints, the keys are whatever fits next, and the result of the last step is drawn on the right as you go, so you're exploring the data and building the routine at the same time. Pressing on something in a result (keep these seven, take the nearest) adds the step that would do it. Mistakes come back as Subroutine's diagnostics with the fixes as keys, and a saved routine is a `my.*` verb that the next one can use.

**Why not a canvas of boxes and wires?** Because it doesn't fit a phone, and because a graph hides order. A routine here is a list of steps, any of which you can open to see the steps inside, which is how you'd explain it to someone out loud.

## How it fits together

<p align="center">
  <img src="docs/how-it-works.svg" alt="Plugins feed the host, which builds one checked catalog and knows who answers; routines become stations; the renderer draws them on the server, in any theme, for a phone, a browser or a wall panel" width="880">
</p>

Boldly is a library first. `cmd/boldly` is a hundred-odd lines of putting the pieces together, and an app of your own looks like this:

```go
runner := &plugin.Runner{Dir: "./plugins", Funcs: std.Plugins()} // executables + in-process plugins
host, err := adapter.New(ctx, runner)                           // one checked catalog, and who answers
u, err := ui.New(host, ui.Options{Skin: "boldly", Routines: []string{"./routines"}})
go u.Schedule(ctx, 15*time.Second)                              // routines that start by themselves
http.ListenAndServe(":8787", u)
```

| Package | What's in it |
| :-- | :-- |
| `adapter` | the host: loads every plugin, checks their routines, tracks who answers, keeps last answers |
| `plugin` | runs plugins, as executables or in-process Go funcs, with roles per verb |
| `ui` | the renderer: stations, the composer, the alert bar, settings, offline copy, themes |
| `view` | how results are shaped and formatted: lists, cards, charts, documents, fields |
| `person` | people, roles, devices from Tailscale, switching person on a shared screen |
| `shelf` | copies of what plays, kept on the device so it plays offline, and your place in it |
| `notice`, `system` | the notice board routines write to, and the systems added in Settings |
| `fetch` | HTTP with timeouts and away detection, for plugins that call APIs |
| `demo` | the made-up house the tests and the first run use |
| `skins` | the Boldly, Neon and Phosphor themes |
| `cmd/boldly` | the server |

Real plugins (Jellyfin, Netdata, SilverBullet, drives) are moving to [boldly-plugins](https://github.com/casaide/boldly-plugins), one folder each.

## What else is out there

There's a lot in this space and we've taken ideas from most of it. What none of them quite give us is an interface that an AI can extend safely while you use it, that you can open up and read, and that looks the same whether it's on a phone, a laptop or a panel on the wall.

| | What it's great at | Where it falls short for this |
| :-- | :-- | :-- |
| **Home Assistant dashboards** | Huge device coverage, cards for everything, a big community | Dashboards and automations are separate worlds, YAML config rather than something you build on a phone, and it's about the house rather than anything you'd want to drive |
| **Grafana** | Beautiful, fast views over metrics and logs | Read-only by nature; it shows you a problem but doesn't give you the key to fix it |
| **Homepage, Homarr** | A tidy start page for self-hosted services | Mostly links out to other apps, which is the thing we're trying to stop doing |
| **Retool, Appsmith** | Building internal tools on top of APIs quickly | Made for developers at desks, screens drawn by hand, nothing you can test against fakes |
| **Apple Shortcuts, Tasker** | Combining what your apps can do, on the phone itself | Tied to one platform, the results don't become screens, no text form to review |
| **Generative UI (v0, Claude artifacts, chat apps that draw widgets)** | A new interface in seconds, from a sentence | Generated fresh each time, so nothing's stable, nothing's checked, and you can't open it up and change one step |

The look owes more to film and TV control panels than to any of these, and the composer owes a lot to Scratch and to Shortcuts.

## Does any of this make sense?

We don't know yet, and that's what the experiment's for. Some of it clearly works: dropping in a plugin and getting its screens is lovely, a station you can open down to plugin verbs is much easier to trust, and Claude is very good at writing plugins against a manifest that tells it off when it's wrong. Whether people who don't program will build their own routines, or will mostly ask Claude to and just press the keys, is the open question, and we're finding out by using it at home, with people who'd never open a terminal.

Next up: plugins bring their own views (a web bundle alongside the verbs, with the declared look as the fallback), the real plugins move to boldly-plugins, and plugins that drive the apps and sites you already have.

Status: experimental. The manifest fields and packages will change, so don't build anything precious on it yet.

## Licence

[Apache-2.0](LICENSE). The Barlow Condensed font in the themes is under the SIL Open Font License, vendored [htmx](https://htmx.org) is 0BSD and [hls.js](https://github.com/video-dev/hls.js) is Apache-2.0.
