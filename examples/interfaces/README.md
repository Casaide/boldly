# Interfaces

The same actions shaped for different hardware. Everything here talks to `boldly serve` over HTTP and knows nothing about the plugins behind it.

| Folder | For |
| :-- | :-- |
| [`web`](web) | `phone.html`, `desktop.html` and `display.html` on one small `boldly.js` |
| [`fourbutton`](fourbutton/main.go) | a 128×64 screen and up, down, OK, back: an action opened into its steps, and a try screen before OK does anything |
| [`voice`](voice/main.go) | a speaker and a yes: the manifest's words read as sentences, worries first, and a question before acting |
| [`terminal`](terminal/boldly.sh) | shell, curl and jq: the one with a keyboard, so it's where a typed row is saved as a new action that every other device then offers |

```sh
go run ./cmd/boldly -plugins examples/plugins -routines examples/routines -files examples/interfaces/web serve
# then open http://localhost:8787/phone.html, /desktop.html or /display.html
```

The other three run on a laptop with no hardware, against the same `serve`:

```sh
go run ./cmd/boldly -plugins examples/plugins -routines examples/routines serve &
```

## Four buttons and a 128×64 screen

Drawn on the terminal, eight lines of 21 letters. The buttons are typed: `u`, `d`, `o`, `b`.

```
$ go run ./examples/interfaces/fourbutton
┌─────────────────────┐        ┌─────────────────────┐        ┌─────────────────────┐
│PLANTS               │        │WATER THE DRY ONES   │        │WOULD                │
│ !Basil       22% wet│        │ made of:            │        │ Water basil         │
│  Fern        64% wet│   o    │   plant.list        │   o    │>OK: do it           │
│  Fiddle-lea… 41% wet│  ───▶  │   list.where        │  ───▶  │ BACK: leave it      │
│>» Water the dry ones│        │   plant.water       │        │                     │
│                     │        │>› Try it            │        │                     │
└─────────────────────┘        └─────────────────────┘        └─────────────────────┘
```

## Voice

It speaks with `say` on a Mac and prints what it says either way. A typed yes stands in for the microphone.

```
$ go run ./examples/interfaces/voice
🔊 Basil, kitchen window, is 22% wet.
🔊 The other 2 are fine.
🔊 Water the dry ones would water basil. Shall I?
yes
🔊 Done.
```

## Terminal

About 30 lines of shell:

```
$ examples/interfaces/terminal/boldly.sh look plant.list
!  Basil            kitchen window  22% wet  Water
   Fern             bathroom        64% wet  Water
   Fiddle-leaf fig  living room     41% wet  Water
$ examples/interfaces/terminal/boldly.sh save "Water again" "$(examples/interfaces/terminal/boldly.sh open water-dry)"
saved water-again: all = plant.list › dry = list.where in: $all.plants … › flow.each $dry.items as p { plant.water id: $p.id }
```

From then on every other interface offers Water again too.

Each of the three has a test that starts a real `boldly serve` on the plants and drives it the way a person would, down to watering the basil: `go test ./examples/interfaces/...`.
