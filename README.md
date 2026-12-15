<h1 align="center"><img src="docs/logo.svg" alt="boldly" width="560"></h1>

<p align="center">
  <img alt="licence: Apache-2.0" src="https://img.shields.io/badge/licence-Apache--2.0-555">
  <img alt="Go 1.26" src="https://img.shields.io/badge/go-1.26-555">
  <img alt="built on Subroutine" src="https://img.shields.io/badge/built%20on-subroutine-555">
  <img alt="status: experimental" src="https://img.shields.io/badge/status-experimental-555">
</p>

<p align="center"><b>A backend for interfaces that meet people where they are.</b><br>
Use your computers productively, whatever their size, shape or format.</p>

## Hello, lamp

Plugins expose what your hardware and software can do, through [Subroutine](https://github.com/casaide/subroutine). A plugin is any program that says what it can do, then answers one request at a time. [This one](examples/hello/lamp) is a pretend lamp in a few lines of shell:

```sh
#!/bin/sh
if [ "$1" = manifest ]; then
  echo 'name: "lamp", version: "0.1.0"
verbs: "lamp.get":    {title: "Is the lamp on?", tier: "read", params: {}}
verbs: "lamp.switch": {title: "Switch the lamp", tier: "act",  params: on: bool}'
  exit
fi
# ...then read one request as JSON and answer it
```

Point Boldly at it:

```sh
go install github.com/casaide/boldly/cmd/boldly@main
git clone https://github.com/casaide/boldly && cd boldly
export SUBROUTINE_PLUGINS=examples/hello
```

<p align="center">
  <img src="docs/demo-hello.svg" alt="A recorded terminal: boldly list lamp shows lamp.get (reads) and lamp.switch (acts); boldly try lamp.switch on true says it would switch the lamp, held back; boldly save Lamp on makes a new action lamp-on made of lamp.switch; boldly run lamp-on says done; boldly run lamp.get says the lamp is on" width="820">
</p>

Because the lamp says switching is an act, Boldly won't do it on a try: it tells you what would happen. Anything you can write as a row of actions can be saved as a new one, like "Lamp on", and every interface on Boldly offers it from then on.

## One action, every device

Boldly draws nothing. It answers with plain data (what there is, what it's made of, what it would do), so each device can show it in its own way. These are the [examples](examples/interfaces), all watering the same dry basil:

<p align="center">
  <img src="docs/devices.png" alt="The same plants on four devices: a phone listing Basil 22% wet with Water buttons; a four-button screen saying WOULD Water basil, OK do it; an e-ink panel with Basil inverted and 1 needs you; a speaker saying Basil is 22% wet, asking Shall I, hearing Yes and saying Done" width="900">
</p>

## Why this exists

Most software hides what a button does behind the button, and the screens were designed months ago by someone guessing what you'd want. Now that Claude can write a plugin or a new routine in a minute, it seems odd to keep doing that. The bet is that an interface can be extended on the spot, by you or by an AI, if everything underneath is small, typed and visible: every capability is a plugin verb ("list the plants", "water the basil"), every bigger action is a routine of those verbs, and a routine you save is a verb the next routine can use.

That needs a backend that can always answer four questions about anything you can press:

| Question | What Boldly does | Why |
| :-- | :-- | :-- |
| What can I do here? | Lists every action, from every plugin and every routine, each saying whether it only reads or changes something. | An interface can only offer what it knows about, and "acts" is what tells it to be careful. |
| What is this made of? | Opens any action into its steps, as one line and as data, and each step opens in turn, down to plugin verbs. | You can't trust or fix what you can't see inside, and people (and Claude) learn the vocabulary one level at a time. |
| What would it do? | Tries it: the reads run for real, the acts are held back and listed. | The first time something deletes or switches off, you want the list first, against the real system. |
| Can I keep that? | Saves a row of actions, written as one line, as a new action, once it checks. | That's how the vocabulary grows without anyone shipping a new app. |

Who's asking, what they may do and when things run are the host's decisions. Boldly passes the caller to plugins that ask for one, keeps each caller's answers apart, and asks the host (`Host.Allow`) before a verb runs; it doesn't keep a list of people or roles of its own.

## A closer look

The example plugin is a few lines of shell that pretends to know how wet three plants are, and the example routine waters the dry ones:

```
git clone https://github.com/casaide/boldly && cd boldly
go install ./cmd/boldly
export SUBROUTINE_PLUGINS=examples/plugins BOLDLY_ROUTINES=examples/routines
```

`list` says what you can do, and whether each thing only reads or changes something. `open` shows what an action is made of, in the same one-line form `sub` prints and reads, down to the plugin verbs:

<p align="center">
  <img src="docs/demo-open.svg" alt="A recorded terminal: boldly list plants shows plant.list (reads), plant.water (acts), and the routines plants and water-dry; boldly open water-dry shows its steps, plant.list then list.where moisture under 30 then plant.water for each, and says it's made of plant.list, list.where and plant.water" width="820">
</p>

`try` runs the reads for real and holds the acts back, so you see it would water the basil (22% wet) and nothing else before anything happens. `run` does it, and trying again finds nothing left to water:

<p align="center">
  <img src="docs/demo-try.svg" alt="A recorded terminal: boldly try water-dry reads three plants, finds one under 30, and would water the basil, held back; boldly run water-dry says done; trying again finds no dry plants and nothing to hold back" width="820">
</p>

Any row of actions, written as one line, can be kept as a new action once it checks, and it opens, tries and runs like any other (and the next row can use it):

<p align="center">
  <img src="docs/demo-save.svg" alt="A recorded terminal: boldly save Dry ones with a line of plant.list and list.where; it's saved as dry-ones, which reads, and opens into the same two steps" width="820">
</p>

Everything here also comes back as JSON, with `-json`. A [test](cmd/boldly/main_test.go) keeps this example working, and `go run ./scripts/demo` records these pictures again.

## Build your own interface on it

`boldly serve` answers the same questions over HTTP, so anything that can make a request can be an interface: a phone app, a TV, a wall panel or a device with four buttons.

| Call | Answers |
| :-- | :-- |
| `GET /actions` | every action: name, title, verb or routine, reads or acts, its plugin |
| `GET /actions/NAME` | what it's made of: the one-line form, its steps, the actions it uses |
| `POST /actions/NAME/try` | what it read and what it would do, with the acts held back; the body is its args |
| `POST /actions/NAME/run` | what it did |
| `POST /actions/NAME/look` | a read drawn as rows: each item's label, sub, value and state as its manifest describes it, and the acts offered on it, ready to run |
| `POST /actions` | `{"title", "line"}` saved as a new action, once it checks |

[`examples/client`](examples/client/main.go) is the smallest interface we could write on those calls, about 80 lines of Go: it lists the routines, shows what the one you pick is made of and what it would do, and only does it once you say yes. How it looks is entirely its own, which is the point; ours is a different app with the same four calls underneath.

<p align="center">
  <img src="docs/demo-client.svg" alt="A recorded terminal: the example client lists Plants and Water the dry ones, the person picks 2, it shows what that's made of, says it would water the basil, asks Do it, the person says y, and it says Done" width="820">
</p>

From Go you can skip HTTP and use the engine directly:

```go
runner := &plugin.Runner{Dir: "./plugins", Funcs: std.Plugins()} // executables + in-process plugins
host, err := adapter.New(ctx, runner)                           // one checked catalog, and who answers
host.Allow = func(ctx context.Context, role string) bool { … }  // your say on who may call what
e := &act.Engine{Host: host, Dirs: []string{"./routines"}}
all, err := e.List()
trial, err := e.Try(caller.With(ctx, caller.Caller{ID: "ana"}), "water-dry", nil)
```

### Same actions, different hardware

[`examples/interfaces/web`](examples/interfaces/web) is three pages on the same four calls, each about 60 lines of HTML on a 24-line `boldly.js`, because a phone, a desk and a screen across the room want different things from the same actions. Run `boldly -plugins examples/plugins -routines examples/routines -files examples/interfaces/web serve` and open http://localhost:8787/phone.html (or desktop, display).

| | Phone | Desktop | Smart display |
| :-- | :-- | :-- | :-- |
| Has | a thumb, a small screen, a few seconds | a keyboard, a big screen, time | no keyboard, read from across the room, tapped now and then |
| Shows | what's happening right now, and the few things you'd do about it | every action, searchable, with what it's made of | the state of things in big numbers, and one suggestion |
| Doing something | a sheet with what it would do, then Do it | open, try, read the table, Run it; save a new line as an action | tap once to arm it, again to do it |

<p align="center">
  <img src="docs/interfaces-phone.png" alt="Phone: Right now lists Basil 22% wet with an amber dot, Fern and Fiddle-leaf fig green, each with a Water button" width="200">
  <img src="docs/interfaces-phone-sheet.png" alt="Phone sheet: Water the dry ones, its one-line form, It would: Water Basil, Cancel and Do it" width="200">
</p>
<p align="center">
  <img src="docs/interfaces-desktop.png" alt="Desktop: all actions on the left with a search box, the opened routine in the middle with what it's made of, and the trial on the right: what it read and Would Water Basil" width="820">
</p>
<p align="center">
  <img src="docs/interfaces-display.png" alt="Smart display: a big clock, three tiles 22% wet Basil in amber, 64% Fern and 41% Fiddle-leaf fig, and at the bottom Water the dry ones: Water Basil" width="820">
</p>

None of them knows about plants. A trial says what each thing is (its label, its state, the actions you can take on it) and which held-back act touches what, so "Water Basil" comes from the plugin's own words and any plugin you add shows up the same way.

The same plants go past screens too, in [`examples/interfaces`](examples/interfaces), each on the same calls and laid out for what its hardware can do.

An e-ink panel by the door, 296×128 and black and white, with what needs you inverted. It only redraws when a row changes, because e-ink flashes:

<p align="center">
  <img src="docs/interfaces-eink.png" alt="A black and white panel: Plants, the time, Basil 22% wet inverted, Fern 64% wet, Fiddle-leaf fig 41% wet, 1 needs you" width="444">
</p>

A device with four buttons and a 128×64 screen. OK opens an action into its steps, and a try screen says what OK would do before it does it:

<p align="center">
  <img src="docs/demo-fourbutton.svg" alt="Three drawings of a 128 by 64 screen: Plants with Basil marked and Water the dry ones selected; Water the dry ones opened into plant.list, list.where and plant.water with Try it; Would: Water basil, OK do it, Back leave it" width="727">
</p>

A speaker. It reads the manifest's words as sentences, says the worrying ones first, and asks before acting:

<p align="center">
  <img src="docs/demo-voice.svg" alt="A recorded terminal: Basil, kitchen window, is 22% wet. The other 2 are fine. Water the dry ones would water basil. Shall I? yes. Done." width="542">
</p>

A shell script, about 30 lines of curl and jq. It's the one with a keyboard, so it's where a typed row is saved as a new action, which every other device here then offers:

<p align="center">
  <img src="docs/demo-terminal.svg" alt="A recorded terminal: boldly.sh look plant.list shows the three plants with Basil marked; boldly.sh save Water again with the routine's line saves water-again; boldly.sh list shows water-again beside water-dry" width="820">
</p>

## Plugins

Plugins are [Subroutine plugins](https://github.com/casaide/subroutine#a-plugin-is-a-few-lines-of-anything): an executable that prints its manifest when asked and otherwise answers one JSON call, or a Go func doing the same in-process. This is the top of [`examples/plugins/plants`](examples/plugins/plants):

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
```

The manifest says what a plant is (a name, a spot, how wet, and when that's a worry) as well as what you can do with one. That's description rather than styling; it lets any interface say "Basil is 22% wet" without knowing what a plant is, and draw it however it likes. A plugin can also bring routines of its own, so installing it brings its actions with it. Real plugins (Jellyfin, Netdata, SilverBullet, drives, and a driver that reaches websites) are in [boldly-plugins](https://github.com/casaide/boldly-plugins).

## Packages

| Package | What's in it |
| :-- | :-- |
| `act` | the engine: list, open, try, run, look at and save actions |
| `adapter` | the host: loads every plugin, checks the catalog, tracks which sources answer, keeps last answers |
| `plugin` | runs plugins, as executables or in-process Go funcs |
| `caller` | who an action runs for, as the host says, and their accounts in each source |
| `view` | what a result is: lists, cards, charts, documents, fields, as data |
| `notice` | a board routines can leave notices on, as a plugin |
| `fetch` | HTTP with timeouts and away detection, for plugins that call APIs |
| `demo` | made-up plugins (films, notes, a machine, a radio) for tests and `-demo` |
| `cmd/boldly` | the command line and HTTP answers above |
| `examples` | the plants plugin, the routine that waters the dry ones, and the example client |

## What else is out there

The closest things are the ones that combine actions rather than the ones that show data. Apple Shortcuts and Tasker are very good at stringing together what your apps can do on a phone, but they're tied to one platform and there's no text form you can read or review. Node-RED is great at wiring things up, though as a canvas of boxes and wires it doesn't fit a phone and hides the order things happen in. MCP gives an AI a list of tools, which is close to what a plugin's manifest is; what it doesn't have is a person opening a tool up, trying it with its effects held back, and saving a row of them as a new one.

## Does any of this make sense?

We don't know yet, which is the point of the experiment. Some of it clearly works: Claude is very good at writing plugins against a manifest that tells it off when it's wrong, and an action you can open down to plugin verbs is much easier to trust. Whether people who don't program will build their own actions, or mostly ask Claude to and just press them, is the open question, and we're finding out by using it at home.

Status: experimental. The manifest fields and packages will change, so don't build anything precious on it yet.

## Licence

[Apache-2.0](LICENSE).
