# Boldly on screens

One page for screens that aren't phones: a tablet on the counter, a screen on
the wall, a TV. It reads the same kind of folder as the Boldly launcher
(`theme.cue`, `widgets/*.cue`) plus one file per screen, `screens/<name>.cue`,
whose `kind` is `tablet`, `wall` or `tv`. Widgets are drawn from the launcher's
components (Column, Row, Text, Bar, List, Button), so one widget file works on
the phone and here.

Live values come from `boldly serve`: each source in `folder/live.cue` is a
read, tried for real every 30 seconds. A widget or row whose source has no
plugin stays off the screen. Anything that acts asks first: one press says
what it would do, a second does it.

```sh
export JELLYFIN_URL=… JELLYFIN_CONFIG='{"apiKey": "…"}'   # and any other plugin
jellyfin routes 127.0.0.1:8788 &   # its posters and streams, passed on below
boldly -plugins ~/.local/share/subroutine/plugins -files examples/interfaces/screens \
  -proxy /stream/=http://127.0.0.1:8788 -listen 0.0.0.0:8787 serve
```

Then open `http://<host>:8787/#tv` on the TV (`#tablet`, `#wall` elsewhere).
On a TV the remote's arrows move between things, OK presses, Back closes.
A TV browser that steers a cursor instead gets hover, ‹ › at each row's ends,
and rows that keep their place when the page refreshes.

With `play: "here"` in the screen file, a film or episode plays on the screen
itself, from where it was left (the file as it is, else HLS, else one plain
stream made from that point), and its place goes back to the library as it
plays. A series plays the episode part way through, else the first unwatched.
Any other `play` names a Jellyfin player in `device.list` to send it to.
Opened without `boldly serve` (any static server), it shows made-up values.

No libraries and no build step. It keeps to what older TV browsers run: no
`??` or `?.`, no `color-mix()`, grid gaps rather than flex gaps.
