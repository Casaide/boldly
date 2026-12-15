# boldly

<p>
  <img alt="licence: Apache-2.0" src="https://img.shields.io/badge/licence-Apache--2.0-555">
  <img alt="Go 1.26" src="https://img.shields.io/badge/go-1.26-555">
  <img alt="built on Subroutine" src="https://img.shields.io/badge/built%20on-subroutine-555">
  <img alt="status: experimental" src="https://img.shields.io/badge/status-experimental-555">
</p>

Boldly is the engine behind an experiment in how people will use computers once the computer can build its own interface. Every action you can take is visible, every action opens up into the smaller actions it's made of, and any row of actions can be saved as a new one. Plugins bring what a source can do (a media server, a machine, a website), and [Subroutine](https://github.com/casaide/subroutine) is the language the actions are written in.

Boldly draws nothing. It answers with data (which actions there are, what each is made of, what it would do, what it did) and whatever sits on top decides how that looks, on a phone, a TV, a speaker or a device with four buttons. We build our own app on it, which isn't in this repo.

<p align="center">
  <img src="docs/how-it-works.svg" alt="Plugins feed Subroutine, where actions are small typed programs; Boldly lists every action, opens one into its steps, tries it with its acts held back, runs it and saves a row as a new one; the interface on top is the host's, and isn't in this repo" width="900">
</p>

## Why this exists

Most software hides what a button does behind the button, and the screens were designed months ago by someone guessing what you'd want. Now that Claude can write a plugin or a new routine in a minute, it seems odd to keep doing that. The bet is that an interface can be extended on the spot, by you or by an AI, if everything underneath is small, typed and visible: every capability is a plugin verb ("list the plants", "water the basil"), every bigger action is a routine of those verbs, and a routine you save is a verb the next routine can use.

That needs an engine that can always answer four questions about anything you can press:

| Question | What Boldly does | Why |
| :-- | :-- | :-- |
| What can I do here? | Lists every action, from every plugin and every routine, each saying whether it only reads or changes something. | An interface can only offer what it knows about, and "acts" is what tells it to be careful. |
| What is this made of? | Opens any action into its steps, as one line and as data, and each step opens in turn, down to plugin verbs. | You can't trust or fix what you can't see inside, and people (and Claude) learn the vocabulary one level at a time. |
| What would it do? | Tries it: the reads run for real, the acts are held back and listed. | The first time something deletes or switches off, you want the list first, against the real system. |
| Can I keep that? | Saves a row of actions, written as one line, as a new action, once it checks. | That's how the vocabulary grows without anyone shipping a new app. |

Who's asking, what they may do and when things run are the host's decisions. Boldly passes the caller to plugins that ask for one, keeps each caller's answers apart, and asks the host (`Host.Allow`) before a verb runs; it doesn't keep a list of people or roles of its own.

## Try it

The example plugin is a few lines of shell that pretends to know how wet three plants are, and the example routine waters the dry ones:

```
git clone https://github.com/casaide/boldly && cd boldly
go run ./cmd/boldly -plugins examples/plugins -routines examples/routines list
```

`open` shows what an action is made of:

```
$ go run ./cmd/boldly -plugins examples/plugins -routines examples/routines open water-dry
  "says": "title \"Water the dry ones\" › all = plant.list › dry = list.where in: $all.plants field: moisture op: \"<\" value: 30 › flow.each $dry.items as p { plant.water id: $p.id }",
  "runs": ["plant.list", "list.where", "plant.water"],
```

`try` reads the plants for real and holds the watering back, so you see it would water the basil (22% wet) and nothing else:

```
$ go run ./cmd/boldly … try water-dry
  "held": [{"verb": "plant.water", "title": "Water", "params": {"id": "basil"}}]
```

`run` does it, and `save` keeps any row as a new action (`save "Water again" '<the line>'`). `serve` answers the same over HTTP (`GET /actions`, `GET /actions/NAME`, `POST /actions/NAME/try`, `POST /actions/NAME/run`, `POST /actions`), which is how an app on another device uses it. A [test](cmd/boldly/main_test.go) keeps this example working.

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

## Using it from Go

```go
runner := &plugin.Runner{Dir: "./plugins", Funcs: std.Plugins()} // executables + in-process plugins
host, err := adapter.New(ctx, runner)                           // one checked catalog, and who answers
host.Allow = func(ctx context.Context, role string) bool { … }  // your say on who may call what
e := &act.Engine{Host: host, Dirs: []string{"./routines"}}
all, err := e.List()
trial, err := e.Try(caller.With(ctx, caller.Caller{ID: "ana"}), "water-dry", nil)
```

| Package | What's in it |
| :-- | :-- |
| `act` | the engine: list, open, try, run and save actions |
| `adapter` | the host: loads every plugin, checks the catalog, tracks which sources answer, keeps last answers |
| `plugin` | runs plugins, as executables or in-process Go funcs |
| `caller` | who an action runs for, as the host says, and their accounts in each source |
| `view` | what a result is: lists, cards, charts, documents, fields, as data |
| `notice` | a board routines can leave notices on, as a plugin |
| `fetch` | HTTP with timeouts and away detection, for plugins that call APIs |
| `demo` | made-up plugins (films, notes, a machine, a radio) for tests and `-demo` |
| `cmd/boldly` | the command line and HTTP answers above |

## What else is out there

The closest things are the ones that combine actions rather than the ones that show data. Apple Shortcuts and Tasker are very good at stringing together what your apps can do on a phone, but they're tied to one platform and there's no text form you can read or review. Node-RED is great at wiring things up, though as a canvas of boxes and wires it doesn't fit a phone and hides the order things happen in. MCP gives an AI a list of tools, which is close to what a plugin's manifest is; what it doesn't have is a person opening a tool up, trying it with its effects held back, and saving a row of them as a new one.

## Does any of this make sense?

We don't know yet, which is the point of the experiment. Some of it clearly works: Claude is very good at writing plugins against a manifest that tells it off when it's wrong, and an action you can open down to plugin verbs is much easier to trust. Whether people who don't program will build their own actions, or mostly ask Claude to and just press them, is the open question, and we're finding out by using it at home.

Status: experimental. The manifest fields and packages will change, so don't build anything precious on it yet.

## Licence

[Apache-2.0](LICENSE).
