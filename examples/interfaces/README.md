# Interfaces

The same actions shaped for different hardware. Everything here talks to `boldly serve` over HTTP and knows nothing about the plugins behind it.

| Folder | For |
| :-- | :-- |
| [`web`](web) | `phone.html`, `desktop.html` and `display.html` on one small `boldly.js` |

```sh
go run ./cmd/boldly -plugins examples/plugins -routines examples/routines -files examples/interfaces/web serve
# then open http://localhost:8787/phone.html, /desktop.html or /display.html
```
